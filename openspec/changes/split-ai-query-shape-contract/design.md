# Design

## Context

See [proposal.md](proposal.md) for motivation and the query-shape-routing
specification for externally observable behavior. The current model contract
is one discriminated `ordinary`/`cross` document. It asks the model to fill
both semantic scope and fields that the application already uniquely owns.
The Runner validates that document before grounding it in the serving
snapshot, then executes application-owned cross statistics.

## Goals / Non-Goals

**Goals:**

- Give the Runner one deep query-shape interface that hides transport-specific
  route and scope decoding behind two small semantic decisions.
- Remove every fixed statistics/execution field from model-controlled output.
- Preserve snapshot grounding, one recheck maximum, safe fallback, token
  accounting, existing public streaming behavior, and audit privacy.
- Let Flash strict output use flat schemas without depending on a conditional
  union.

**Non-Goals:**

- No new public endpoint, Serving tool, historical cross curve, or database
  migration is needed.
- This change does not change service-mode classification, ordinary tool
  planning, final delivery, or the right-side chart application flow.
- It does not make model output authoritative over formal values or data
  access.

## Decisions

### 1. Replace the union document with route then scope contracts

Replace `QueryShapeDecision` with two semantic values:

- `QueryRouteDecision` has a version and `ordinary` or `cross` route only.
- `CrossScopeProposal` has a version plus ordered sub-queries consisting only
  of filters (dimension, literal term, include/exclude) and one group.

The provider interface exposes `DecideQueryRoute` and `DecideCrossScope`,
with usage-aware variants. The Runner calls scope only after an accepted
cross route. A route correction remains the only recheck: it is a second
route call carrying the existing bounded server-authored evidence. An invalid
scope does not begin another model loop.

This is preferred over a `oneOf` or `if/then/else` rewrite because such a
rewrite leaves the model responsible for selecting and satisfying two
incompatible object shapes. It is also preferred over deterministic routing:
the model still decides whether a non-obvious expression is cross, while the
application remains the final validator.

### 2. Synthesize execution policy from trusted application inputs

After `CrossScopeProposal` passes literal-query ownership and formal-snapshot
validation, application code constructs the existing cross evidence and
statistics plan. It assigns `current_effective_jobs`, descending order,
requested-or-default limit, independent curve behavior, and generated IDs.

The user wording and existing deterministic helpers remain the source for a
display limit. The model cannot provide an alternative statistic, order,
limit, or curve setting because those fields are absent from the wire
contract. The existing cross plan builder and executor continue to be the
only path to Serving statistics.

### 3. Use two flat Qwen request schemas per profile

Add one route schema and one cross-scope schema. The route schema is a small
object with a route enum. The scope schema only defines filter/group objects
and has no conditional keywords or execution-policy properties. Prompts are
likewise separated by responsibility.

For `qwen3.7-flash`, both use strict JSON Schema, omit `tools` and
`max_tokens`, and use distinct operation names in safe DEBUG traces. For the
existing `qwen-plus` profile, both retain JSON Object transport but decode
through the same local contracts. Tool planning and final delivery keep their
existing profiles.

The old JSON Object transformations for a single ordinary filter and `count`
are removed: neither field can exist in the new route/scope contracts. This
is a deliberately narrowing internal incompatibility, covered by adapter
tests rather than permissive normalization.

### 4. Preserve bounded fallback semantics

If initial route is ordinary/invalid/unavailable while formal evidence proves
a complete cross scope, request one corrected route. If it accepts `cross`,
request its scope. If the correction or a subsequent scope cannot be used,
use the complete application scope; otherwise retain the established ordinary
or safe inability behavior without a global substitute.

If the initial route is `cross` but scope validation fails, use the complete
high-confidence application scope when available; otherwise return the safe
scoped failure. Never fall back from a proposed scoped cross request to a
global ranking.

### 5. Make stage transitions observable without changing public events

Keep aggregate audit route and correction enums unchanged. Extend controlled
DEBUG query-shape event operation values to distinguish route initial,
route correction, and scope. Continue to record only approved model names,
token totals, HTTP status, closed stage/status enums, and safe error code or
field. Do not add model text to normal audit or public NDJSON.

## Risks / Trade-offs

- [Cross requests add a scope call after route selection] → ordinary requests
  retain one call; cross statistics are already the exceptional path, and the
  smaller calls reduce output ambiguity.
- [A model returns cross but invalid scope] → no extra retry is introduced;
  complete formal evidence enables existing safe fallback, otherwise no global
  substitute is allowed.
- [Existing test fakes implement the old provider interface] → update all
  adapters in the same TDD slices so production and test paths cannot diverge.
- [JSON Object responses from Plus retain flexibility] → strict local decode
  rejects all old execution-policy fields, making the semantic contract the
  same for both model profiles.
- [Flash still makes semantic scope errors] → literal-query/snapshot
  validation and fallback remain authoritative; the redesign removes only
  application-owned constants from its error surface.

## Migration Plan

1. Add red contract tests for route-only and scope-only decoding, execution
   field rejection, and application synthesis.
2. Implement the contracts, provider seams, Qwen request profiles, and Runner
   state transition slices until each new test is green.
3. Run complete backend tests and strict OpenSpec validation. Do not deploy in
   this change without separate user authorization.
4. A rollback restores the prior binary; no data schema or persisted record
   requires rollback.
