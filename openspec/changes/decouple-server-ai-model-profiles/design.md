# Design

## Context

See [proposal.md](proposal.md) for the motivation and the four capability
specifications for externally observable requirements. Today, model identity is
implemented in several independent places: online trend requests construct a
Qwen request with a literal model name, query-shape has a separate two-model
switch, JD workers construct fixed Plus/Flash request and price profiles, and
the JD persistence layer has SQL and trigger guards that name `qwen-plus`.
The controlled evaluator also reports a fixed model identity.

The provider endpoint and credentials are deliberately not model settings. The
endpoint is derived from the existing root-only workspace configuration and
credentials remain outside application configuration. The new design must not
turn a profile into a caller-controlled provider URL or a public API feature.

## Goals / Non-Goals

**Goals:**

- Make a complete, validated profile/role configuration the only source of
  model identity for new online, worker, and evaluator calls.
- Carry a stable, non-secret profile snapshot through audits, evaluation
  artifacts, JD candidate configurations, budget reservation, and release
  gates.
- Permit an operator to add or switch an approved profile by changing only
  root-owned runtime configuration and recreating the affected service from
  the same image.
- Retain all current contract, tool, response, token, origin, and redaction
  safeguards when a profile is changed.

**Non-Goals:**

- Live mutation of model selection in an already running process; a controlled
  configuration update and service recreation is the activation boundary.
- Adding a user-facing model selector, arbitrary provider integration, or
  automatic production cutover to a newer model.
- Reprocessing JD facts, rewriting historic audit/configuration records, or
  replacing the pending query-shape benchmark admission decision.
- Introducing LangChain, LangGraph, or a generic workflow framework. The
  existing application-owned orchestration remains authoritative.

## Decisions

### 1. Use one closed, versioned root-owned profile registry

Add a shared `internal/aimodel` module that parses one strict, versioned
non-secret runtime document, supplied through the existing root-owned Compose
environment file as `MROLESCOPE_AI_MODEL_REGISTRY_JSON`. The document contains
named profiles and bindings, not credentials or a URL. Each profile contains:

- a stable profile ID and immutable profile version;
- the provider model ID and supported provider integration kind;
- explicit `strict_schema`, `tool_calling`, `streaming_text`, and
  `non_streaming_text` capabilities;
- positive input/output token bounds; and
- a versioned price/accounting snapshot with positive unit values.

The parser rejects unknown schema versions, duplicate IDs, blank or malformed
fields, non-positive bounds/prices, unsupported provider kinds, and bindings
to absent profiles. It canonicalizes the non-secret profile snapshot and
derives a SHA-256 identity for audit/configuration records. A later edit must
use a new profile version; it cannot alter stored snapshots.

Provider origin construction stays in the current provider adapter and keeps
using the existing root-only workspace configuration. No profile field may
specify an endpoint, credential, request header, prompt, or arbitrary provider
option. This makes the registry a closed allowlist, rather than a second
provider configuration surface.

An explicit runtime document is chosen over Go constants and per-role model
environment variables because all role bindings, abilities, price data, and
identity validation need one atomic configuration review. It is chosen over a
database registry because the configuration must be available before model
calls and must not create a public or application-writable switching surface.

### 2. Bind application roles, not arbitrary calls, to profiles

The registry has fixed role names. The online roles are `classifier`,
`query-route`, `cross-scope`, `planning`, `finalization`, `draft-explanation`,
`cross-insight`, and `assistant-reply`; the worker and evaluator have their
own fixed consumer roles. Application startup resolves and validates every
role needed by that process. A role can share a profile but cannot fall back to
a literal model name.

Each call site asks the resolver for its role and required capabilities. The
operation keeps owning its schema, tool list, response format, timeouts, and
maximum token policy; the effective output bound is the lower of that policy
and the profile bound. Thus a profile may constrain a call but never expand an
application safety limit or weaken a strict/tool contract.

The isolated DEBUG comparison keeps its existing authenticated boundary but
may name only a validated profile ID, and only for `query-route` and
`cross-scope`. It does not accept a raw model ID or alter other roles. Public
HTTP input and persisted user state are ignored for profile selection.

This role model is preferred to passing a model name through every provider
method because it makes omissions fail during construction, communicates the
contract required by each turn, and prevents accidental coupling of a future
model experiment to unrelated turns.

### 3. Adapt existing Qwen clients through resolved profile snapshots

`QwenIntentProvider` and the JD-analysis Qwen client receive a resolver (or a
validated immutable profile map) at construction. They construct each
compatible request from the selected role profile, while preserving the
existing trusted endpoint construction and response-contract validation.
Existing helpers that only permit `qwen-plus`/Flash or fixed 10k/5k bounds are
replaced with profile validation at the call boundary.

The current query-shape context override is replaced by a scoped approved
profile override, not another model-specific selector. It applies only after
the registry verifies compatibility for both query-shape roles. This prevents
the evaluator, DEBUG mode, or a future benchmark from accidentally bypassing
the same constraints as normal traffic.

Keeping the Qwen-compatible adapter is intentional: it is a narrow transport
boundary that already preserves credential and origin safety. A provider
plugin framework is premature until a second provider is an approved product
requirement.

### 4. Persist an immutable profile identity alongside the existing JD model snapshot

Add an additive migration for `ai_analysis_configurations` with nullable
legacy-compatible fields `model_profile_id`, `model_profile_version`, and
`model_profile_sha256`. New configurations must populate all three from the
resolved registry snapshot; historical rows retain `NULL` and continue to use
their existing `model`, request profile, and price fields for audit reads.

The migration also replaces model-literal eligibility in database functions,
queries, and release checks with configuration status plus a complete frozen
approved-profile identity. The existing configuration immutability trigger is
extended to protect the new fields. Candidate preparation persists request
bounds and pricing from the same resolved profile; reservations, usage checks,
output audit, expansion, review, and publication read the stored configuration
snapshot rather than consulting the mutable registry again.

This preserves reproducibility: an operator may revise profile `foo` in the
registry, but a trial created with `foo@v1` never inherits `foo@v2` pricing or
limits. Nullable additive columns are preferred to rewriting history or
requiring an unsafe one-time inference of which modern profile produced an old
`qwen-plus` row.

### 5. Make controlled evaluation explicit and traceable

The real-provider evaluator requires a selected approved evaluation profile;
fixture execution remains profile-free. The evaluator validates the selected
profile against every role its run will exercise, constructs a resolver that
binds those roles to that profile for the run, and writes profile ID, version,
model ID, and snapshot digest to its bounded version/run/trace artifacts.

There is no default real evaluation profile and no retry through a different
profile after a provider or contract error. This keeps model comparison
honest. A controlled command/configuration can choose an ID only after the
registry has allowed it; it cannot supply a raw model or provider URL.

### 6. Sequence this architecture before the query-shape Flash admission gate

`add-query-shape-flash-benchmark-gate` remains the consumer that decides
whether a distinct query-shape profile may be admitted. Before that change is
implemented, its plan must be updated to replace
`MROLESCOPE_AI_TREND_QUERY_SHAPE_MODEL` and raw Qwen model names with the
profile registry's `query-route`/`cross-scope` bindings and approved DEBUG
profile override. This change intentionally does not decide that Flash should
serve live traffic.

## Risks / Trade-offs

- **A malformed root document can stop an affected service at boot** → Fail
  closed is deliberate; add focused parser tests, a deployment preflight, and
  retain the last reviewed configuration for rollback.
- **A profile claims capabilities a provider does not actually honor** → Keep
  current response-contract validation and use controlled evaluation/DEBUG
  results as evidence before changing a live role binding.
- **The single JSON value becomes difficult to review** → Use a documented,
  canonical schema, bounded field sizes, deterministic formatting/digest, and
  a config-validation command/preflight that emits no credentials.
- **Legacy SQL conditions are missed during refactor** → Add migration and
  repository tests that exercise preparation, reservation, review, release,
  and historical reads; search for legacy literal guards as a completion gate.
- **Profile changes surprise a long-lived request** → Configuration is loaded
  once per process; a request sees one immutable resolver, and activation is a
  controlled recreation rather than hot reload.

## Migration Plan

1. Implement and test the registry, resolver, profile snapshot types, and
   configuration preflight without changing the active model selection.
2. Add the additive database migration and update JD configuration/repository
   code so newly created configurations require frozen profile metadata while
   historic rows remain readable.
3. Convert online trend, worker, and evaluator construction to the resolver;
   remove raw-model fallbacks and model-name checks that would reject a valid
   profile.
4. Add the reviewed root-owned runtime document binding every existing role to
   the current Qwen Plus-equivalent profile. Recreate the relevant services
   from the same immutable image and verify no public request can override it.
5. Run focused unit/repository/evaluator checks, then a controlled real-model
   test against a compatible alternative profile before any later role-binding
   change. The formal query-shape benchmark remains the approval mechanism for
   the pending Flash experiment.

Rollback selects the previously reviewed profile binding and recreates the
affected service. The database migration is additive and historic records are
untouched, so rollback does not require data deletion or a destructive schema
downgrade.
