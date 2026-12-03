# Proposal

## Why

The server currently embeds `qwen-plus` in online trend turns, JD-analysis
workers, controlled trial/audit gates, and evaluation metadata. The announced
retirement of that model exposes an immediate availability risk, while every
future model experiment would otherwise require a code change, rebuild, and
an error-prone sweep of unrelated model-specific guards.

## What Changes

- Introduce root-owned, non-secret model profiles that declare a provider
  model ID, supported invocation capabilities, request-token bounds, and
  versioned pricing/accounting inputs without allowing callers to select an
  arbitrary endpoint or send a model name in a public request.
- Bind each online trend Agent role to an approved profile at runtime, so
  classifier, query-route, cross-scope, planning/finalization, reply, and
  cross-insight turns select models through one validated resolver rather than
  hard-coded literals. A role may share a profile with another role.
- Replace Worker, controlled JD-analysis, review/audit, and budget rules that
  assume fixed Plus/Flash identities with immutable configuration snapshots
  derived from approved model profiles. Historical configurations remain
  readable and auditable under their recorded model/pricing identity.
- Make offline and controlled evaluation choose and report an approved model
  profile explicitly, so a benchmark never silently reports one model while
  invoking another.
- Preserve the existing provider origin, credential boundary, safe debug
  redaction, Agent contracts, and application-owned execution policy. This
  change does not automatically switch production from Qwen Plus to a new
  model.

## Capabilities

### New Capabilities

- `ai-model-profile-registry`: Root-owned runtime configuration defines and
  validates approved, non-secret AI model profiles with their invocation and
  accounting capabilities.
- `trend-agent-model-role-binding`: Online trend Agent turns resolve their
  model by validated role binding, with no end-user model-selection surface.
- `jd-analysis-model-profile-accounting`: JD-analysis trials, audit/review,
  and budget gates derive immutable, auditable model and pricing snapshots
  from approved profiles rather than fixed Plus/Flash names.
- `ai-evaluation-model-profile-selection`: Controlled evaluations explicitly
  select an approved profile and record the actual profile/model used in their
  reproducible artifacts.

### Modified Capabilities

- None.

## Impact

- Affected runtime: `internal/config`, a shared AI-model profile/resolver
  module, `internal/aitrend`, `internal/jdanalysis`, `cmd/api`, `cmd/worker`,
  and `cmd/ai-evaluation`.
- Affected deployment: root-owned API/Worker/evaluation runtime configuration,
  remote Compose environment allowlists and deployment safety checks.
- Affected persistence: an additive, non-destructive migration records
  profile-derived immutable identities for newly created AI configurations and
  audit records. No JD or Serving data backfill is required, and historical
  records remain readable under their existing identity.
- Related work: `add-query-shape-flash-benchmark-gate` consumes the role
  binding capability for its isolated Flash gate; this change does not
  implement that benchmark itself.
