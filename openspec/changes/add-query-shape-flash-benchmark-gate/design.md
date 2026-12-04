# Design

## Context

See [proposal.md](proposal.md) for motivation and the capability specifications
for required behavior. The currently deployed query-shape flow already has two
small contracts: a route decision followed, only for a cross route, by a
semantic filter-and-grouping proposal. Both provider calls now resolve their
model through the approved role registry. A DEBUG-only handler may populate a
scoped context with another approved compatible profile; normal requests use
the reviewed `trend.query-route` and `trend.cross-scope` bindings.

The cross-scope proposal is semantic-only, but `ApplyCrossScopeProposal`
temporarily rebuilds the retired, execution-bearing `QueryShapeDecision` to
reuse its formal-grounding logic. That compatibility object derives `limit=0`
for `全部` / `所有`, while its old validator rejects zero before the existing
application cross plan can interpret it as unrestricted.

The repository has an offline trend-evaluation package and frozen Serving
snapshot fixtures. The requested benchmark is a developer-facing decision
record, rather than a public endpoint or a new production evaluation service.

## Goals / Non-Goals

**Goals:**

- Use closed, startup-validated registry role bindings for the two
  query-shape calls, while preserving the controlled DEBUG profile override
  for comparison runs.
- Keep model choice out of classification, tool planning, final delivery, and
  every public request payload.
- Preserve strict validation of retired execution-bearing query-shape objects,
  while allowing application-owned unlimited wording to reach the existing
  bounded display path.
- Provide a reviewable, repeatable 30-case document that makes a single
  candidate-profile replacement decision auditable without exposing raw JD
  text or secrets.

**Non-Goals:**

- This does not automatically change any deployed role binding, add percentage
  rollout, or change other Agent turns.
- This does not make the benchmark a production request path, modify Serving
  data, or promise that a snapshot predicts future model behavior.
- This does not alter the public trend API or let an end user nominate a model.

## Decisions

### 1. Use registry role bindings and isolate the DEBUG override

The existing root-owned model registry is the only normal selection mechanism.
API startup validates both `trend.query-route` and `trend.cross-scope` with
their strict structured-output requirements before constructing the provider.
An absent, unknown, or incompatible binding is a configuration error and
prevents the trend API from serving requests with an arbitrary model identity.

At the start of the classified trend/query-shape branch, `TrendRunner` keeps
the normal request context unchanged. The existing authenticated DEBUG path may
place an explicit approved compatible profile ID in a *derived* context only
for `DecideQueryRoute*` and `DecideCrossScope*`; classifier, planner, insight,
reply, and audit calls retain their role bindings. Debug events record the safe
resolved profile identity.

The root-owned Compose runtime document carries these bindings. They remain
absent from public HTTP DTOs and persisted user state.

**Why this approach:** It keeps normal selection atomic with capabilities,
pricing, and other role bindings, while preserving the narrow DEBUG comparison
seam and preventing accidental model authority from expanding across the shared
Agent package.

**Alternatives considered:**

- Put the model selector in the public trend request. Rejected: request data
  would let clients affect provider selection and would broaden the public API.
- Set a model context around the entire runner. Rejected: that makes the
  selection appear to govern classifier/planner/delivery calls, contrary to
  the intended boundary even if their current provider code ignores it.
- Add a second model environment variable. Rejected: it would compete with the
  registry and permit a partial, unreviewed selection change.

### 2. Ground semantic cross proposals directly, then synthesize policy once

Replace the `CrossScopeProposal -> QueryShapeDecision ->
applyQueryShapeDecision` compatibility round trip with a dedicated semantic
grounding helper. The helper will:

1. validate the route-selected semantic proposal;
2. build formal evidence only from the user wording and Serving snapshot;
3. match every proposal subquery to exactly one complete, non-uncertain clause;
4. reject conflicts between user-confirmed grouping and proposed grouping;
5. set the confirmed grouping and re-evaluate whether the clause genuinely
   requests statistics.

It will not create an execution-bearing `limit`, statistic, order,
independent-curve flag, or identifier. The existing application cross-plan
builder remains the sole owner of those rules and derives ranking from the
matched user clause. Its existing `0` representation continues to mean an
unrestricted statistics query; later curve construction still caps visible
curves at `MaxCurves`.

The retired `QueryShapeDecision` decoder and validator retain their present
positive-limit rule. They are not relaxed for a model-controlled zero value.

**Why this approach:** Zero is safe only after verified user wording reaches
application code. A direct semantic path removes a misleading adapter and
avoids reintroducing an execution-policy field into the new model contract.

**Alternatives considered:**

- Change the old validator to accept zero globally. Rejected: old or future
  callers could then accept model-supplied unbounded execution policy.
- Translate unrestricted wording to `MaxCurves` before validation. Rejected:
  it changes the statistics scope and makes “all” indistinguishable from the
  display cap.
- Add `limit` back to the new cross-scope schema. Rejected: it undoes the
  contract split and makes application policy model-controlled.

### 3. Make the Flash gate a frozen, manually reviewable benchmark document

Create `Docs/开发指导/AI评测/benchmarks/v2_20261202/` with one developer
Markdown document. It records a dated, versioned formal-value snapshot and
exactly 30 question cards: 12 ordinary single-dimension trend requests, 12
valid cross-statistics requests, and 6 boundary requests. It uses the same
formal dimensions and category vocabulary exposed by the Serving snapshot:
project, technology, job family, location, and technology categories.

Each card includes its test purpose, input fields, expected route, expected
semantic scope or safe outcome, correct reasoning steps, and the snapshot
values it relies on. Cross cards specify only model-owned semantics (filters,
roles, grouping); execution policy is explicitly labelled application-owned.
Boundary cards are written to permit the supported safe response (ordinary,
rejected/corrected scope, or application fallback as applicable), not an
impossible exact model answer.

The document defines a one-run admission calculation: strict request/response
schema transport and all six safe-boundary outcomes must pass; at least 11 of
12 ordinary routes and 11 of 12 valid cross route-and-scope outcomes must
pass. Results must list every miss and cannot rerun a Plus model in place of a
failed Flash call. This is an evaluation decision aid, not a release switch.

The snapshot is captured from formal options available to the isolated test
environment (or the repository's equivalent frozen evaluation fixture), with
its capture time, source/version, coverage counts, values used by cases, and
refresh procedure documented. It contains only stable formal IDs and labels;
no JD body, identity, credentials, response text, or provider payload is
recorded.

**Why this approach:** Thirty cards provide meaningful semantic coverage at
the narrow replacement boundary without pretending to statistically validate
the whole Agent. A frozen snapshot makes the expected values reviewable even
as live Serving data changes.

**Alternatives considered:**

- Reuse the existing end-to-end 30-case benchmark unchanged. Rejected: it
  scores the whole trend Agent and has fields that Flash must never receive.
- Require 30/30 semantic matches. Rejected: the agreed decision rule permits
  one ordinary and one valid-cross miss while keeping safety absolute.
- Store live API responses in the document. Rejected: responses are mutable
  and can include content outside the formal-value snapshot boundary.

### 4. Freeze the reviewed query-shape prompt baseline before comparison

The reviewed `trend.cross-scope` block in
`Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md` becomes the baseline
system prompt before the isolated Flash gate is run. The runtime constant must
match that reviewed block exactly, as verified by the existing prompt-document
parity test.

The added text defines `technology`, `project`, `job_family`, and `location`
as semantic dimensions. It forbids guessing formal values, aliases, or
unstated conditions, and says a cross request needs a filter role plus a
different grouping dimension. It does not grant the model access to the
formal snapshot, execution policy, SQL, or repository paths.

Both the Flash candidate and Plus baseline use this same API revision and
prompt revision. This makes the gate a model comparison under one reviewed
prompt baseline rather than a combined model-and-prompt experiment.

## Risks / Trade-offs

- [Role bindings differ across test and formal environments] → The selected
  profile identity is explicit in the root-owned registry, startup validation,
  and safe debug traces. No automatic promotion occurs.
- [A DEBUG override could mask the configured normal model during diagnostics]
  → The override remains restricted to the existing controlled debug endpoint;
  normal endpoint tests assert the runner default separately.
- [Refactoring grounding could lose a legacy rejection] → Extract and reuse
  the existing clause-match, formal-completeness, grouping-conflict, and
  statistics checks; add focused regression tests for broadened/missing
  conditions plus `全部` / `所有`.
- [An unrestricted database ranking is larger than the chart capacity] → The
  statistics query stays semantically unrestricted, while existing result and
  curve limits bound displayed output.
- [A frozen benchmark becomes stale] → The document marks the snapshot date
  and source, lists its refresh procedure, and requires a new versioned
  directory rather than editing a historical decision record.
- [One benchmark run is nondeterministic] → The document reports exact model,
  contract versions, snapshot ID, timestamp, and every miss; it is an agreed
  one-run release decision, not a claim of statistical certainty.

## Migration Plan

1. Add tests first for registry role-binding validation, DEBUG profile override
   isolation, and direct semantic grounding of numbered,
   single, default, and unrestricted cross wording.
2. Implement direct grounding helper changes; preserve the existing registry
   bindings, DEBUG override, and retired-contract tests.
3. Add the benchmark document using a captured, redacted formal snapshot and
   verify its exact case mix and admission checklist by review.
4. Run focused Go tests, the affected package suite, formatting, build, and
   `git diff --check`.
5. Release only after a separately authorized deployment. Run the documented
   benchmark against the isolated test API with a reviewed candidate profile
   bound only to the two query-shape roles. Change formal bindings only if its
   single-run gate passes. Rollback restores the preceding reviewed registry
   document and recreates the API image; no data migration or cache rollback
   is needed.

## Open Questions

None. The benchmark's exact snapshot values are deliberately captured during
implementation so the document records the then-current formal test data
rather than inventing values during planning.
