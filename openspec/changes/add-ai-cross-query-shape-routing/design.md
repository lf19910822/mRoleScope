# Design

## Context

See [proposal.md](proposal.md) for motivation and the delta spec for required behavior. The current runner calls `classify_service_modes`, loads a formal filter snapshot, and lets `buildCrossScopeEvidence` plus `requiresCrossStatistics` decide whether the application runs `cross_statistics` before the tool-session orchestrator. That deterministic path is safe but misses natural wording such as “后台岗位主要用了哪些技术”. The ordinary path then permits a model-driven global `rank_trend_values` plan.

The existing Qwen adapter deliberately separates a tool-planning request from `FinalizeAgent`, whose response uses strict JSON Schema and has no tools. `cross_statistics` is application-only: a model-supplied tool call is rejected. The new route must preserve both boundaries.

The existing request audit stores counters and a bounded sequence of Serving tool executions, but has no place to distinguish a query-shape decision, correction, or application fallback without conflating them with model-visible tool calls.

## Goals / Non-Goals

**Goals:**

- Add a narrow, testable model contract that identifies the semantic shape of a classified trend request before ordinary tool planning.
- Resolve every selected cross condition against the same formal snapshot, then leave statistics execution and curve construction wholly application-owned.
- Give one evidence-based correction opportunity when high-confidence application evidence conflicts with the first model decision, then progress without an unbounded model loop.
- Make the terminal routing path observable through bounded audit and DEBUG facts without exposing raw JD data, SQL, credentials, or model reasoning.

**Non-Goals:**

- This does not make historical cross-dimension curves available, change the public NDJSON contract, or grant a model any new Serving tool.
- This does not replace the ordinary trend tool planner, alter service-mode classification, or optimize the general global-ranking implementation.
- This does not persist raw user wording, model prompts/responses, or a free-form query plan in production audit records.

## Decisions

### 1. Add a dedicated, no-tool `QueryShapeProvider` contract between classification and planning

Introduce a small internal query-shape contract with a versioned strict schema. It returns an ordered list of `ordinary` or `cross` sub-question shapes. A cross shape contains only:

- the user-supplied wording that names each proposed filter and group role, plus each filter's include/exclude polarity;
- supported filter dimensions and exactly one group dimension;
- a bounded ranking intent (metric/order/display limit); and
- whether ranked values should seed independent single-dimension curves.

The contract does not contain formal option values, SQL, SQL-like filters, job/JD IDs, historical ranges for intersections, or executable tool parameters. Application code maps the user wording to formal values after receiving the proposal.

`QueryShapeProvider` is required for every production Provider that can service a `trend` request; test doubles must implement the same contract. The runner treats a missing query-shape capability as a safe configuration failure rather than silently taking a deterministic cross route. The production Qwen adapter implements it using a dedicated request with `tools` omitted and a strict `response_format` JSON schema. Its correction method uses the same schema and no tools. Token usage is returned through a companion optional usage interface so runner accounting remains complete.

The intended strict-schema Qwen profile (`qwen3.7-plus`) was exercised in the controlled Beijing-workspace acceptance run, but the workspace returned HTTP 403 even though the request was structurally correct. Model entitlement is external to this service and cannot be inferred or repaired from an application error. To keep all trend requests available with the currently authorized model, the query-shape call uses `qwen-plus` with `response_format.type=json_object`, explicitly disables thinking, omits `max_tokens`, and supplies no tools. JSON Object mode gives a bounded valid-JSON transport; the existing versioned strict decoder plus semantic validator remain the authoritative wire and execution boundary. Tool planning and final delivery retain their existing `qwen-plus` profiles: this change does not ask a single model request to combine tools and strict schema, nor does it change the established tool-call behavior.

If the compatibility decision is malformed or unavailable, it is never treated as an executable instruction. When application evidence proves a complete cross scope, the existing one-correction/application-fallback path still prevents a global substitute. When no such scope exists, the runner marks the query-shape route `unavailable` and continues the established ordinary tool planner; this is safe because it neither drops a confirmed filter nor invents a cross statistic. This availability fallback prevents an external model entitlement failure from blocking a plain single-dimension request. A future workspace entitlement for a strict-schema-capable model may replace only this compatibility profile after a separate provider acceptance run; it does not weaken local validation in either case.

The compatibility adapter is intentionally smaller than a second schema. After strict object decoding and before semantic validation, it accepts only two observed, closed transformations: an `ordinary` sub-query with exactly one in-query `include` filter is normalized to the contract's empty filter list (the original question remains the sole trend-planning input), and cross statistic `count` is normalized to `current_effective_jobs` (the only executable cross statistic). It does not normalize exclude filters, multiple filters, values outside the original question, dimensions, grouping, limit, ordering, IDs, or any unknown field. The normal result still passes `ValidateQueryShapeDecision` and, for cross, snapshot grounding before Serving is reached.

This is intentionally a third model turn type rather than a tool-planning prompt extension. Combining it with tool planning would let the model spend tools before the routing decision; combining it with final delivery would recreate the unsupported “tools plus strict response schema” shape. A purely application-rule solution was rejected because the exact failure is a natural expression that the rule list does not reliably recognize.

### 2. Treat formal snapshot evidence as validator and fallback input, not as the only router

After a request is classified as `trend`, the runner loads one formal filter snapshot before choosing a route. Refactor `crossScopeEvidence` into reusable evidence that records confirmed user spans, dimensions, possible grouping, ambiguity, and whether application code can construct a complete current-statistics plan.

The shape validator accepts a model-proposed cross route only when every filter/group wording belongs to the original request, maps to a supported snapshot value or supported category, and produces an unambiguous application cross plan. It rejects unresolved conditions rather than dropping them or widening them to global scope. A valid AI proposal may select a cross route even if legacy wording heuristics did not mark it required.

The same evidence exposes a high-confidence candidate independently of the first model decision. High confidence requires a complete, non-ambiguous filter/group relation from request wording and snapshot values—not merely a word such as “技术” or a model assertion. Existing fixed-rule detection becomes one signal used to build this candidate; it is no longer the sole route gate and cannot bypass the query-shape request. The validator keeps each sub-question's filter polarity, group, metric, order, and limit together rather than transferring any of them to a neighboring sub-question.

This preserves the application-owned `buildApplicationCrossPlan` and `executeApplicationCrossStatistics` boundary. The selected plan supplies the ranked formal values used later to construct at most eight independent historical curves. No model response can execute or repair a statistics query.

### 3. Resolve disagreement once, then use a safe application fallback

When the first shape says ordinary (or is invalid/unavailable) while high-confidence application evidence can build a complete cross plan, issue exactly one correction request. Its server-authored evidence lists the exact relevant user fragments and labels each as `filter` or `group`; it never includes IDs, JD text, unfiltered tool outputs, SQL, or chain-of-thought.

If the correction returns a valid cross shape, use it after normal snapshot validation. If it still says ordinary, is malformed, fails, or times out, do not retry. If the precomputed high-confidence plan is complete, mark the route as application fallback and execute it. If it is not complete, do not manufacture a global answer: preserve the ordinary flow only when it contains no confirmed scoped cross request; otherwise finish with the existing safe inability/partial-result behavior.

The fallback therefore applies only where the application can prove the requested scope. It neither makes a speculative cross query nor lets a global ranking masquerade as one. A broader automatic fallback based only on a model's proposal was rejected because it would turn unverified AI output into a data-access instruction.

### 4. Keep cross statistics and independent curve delivery as two explicit stages

For a validated/application-fallback cross route, first execute current effective-job statistics and retain those records as the text-answer source. Then derive the top formal grouping values and create a normal single-dimension trend intent for independent curves. The existing draft/orchestrator path receives only that application-created intent and may fail independently.

The response generator gets server-authored scope and limitation markers: it identifies the text result as a current effective-job statistic and states that curves are independent historical trends, not filter-plus-group historical intersections. Successful curve candidates enter the existing editable, pending-confirmation Draft flow; no cross route can automatically apply them to the chart configuration. If curve drafting fails after the statistics stage, the runner emits the cross result as partial rather than treating the ranking as absent. This extends the current cross session behavior instead of introducing a composite curve data model.

### 5. Add bounded route outcome fields to aggregate audit and DEBUG records

Add an additive migration and bounded fields to `AuditRecord` for `query_shape_route` and `query_shape_correction_status`. Values are closed enums such as `ordinary`, `ai_cross`, `rechecked_ai_cross`, `application_fallback`, `unavailable`, and `not_attempted`; correction is `not_needed`, `accepted`, `rejected`, `invalid`, `failed`, or `timed_out`. They record no source fragments, formal values, or model content.

DEBUG traces receive dedicated query-shape request/validation/terminal events with the same safe enum metadata. The controlled DEBUG provider trace may already contain model bodies under its existing operator-only redaction and bounds; the new normal audit must not copy those bodies. Query-shape model progress is not emitted as a user-visible Serving tool operation and does not consume the existing twenty-tool budget.

Reusing `AuditToolRecord` was rejected: those rows semantically mean Serving tool calls, affect the capped tool sequence, and would make route metadata indistinguishable from a real data read. Encoding route state into a generic validation status was rejected because it loses the correction outcome required for diagnosis.

## Risks / Trade-offs

- [An extra model request adds latency and failure surface] → The request is bounded, uses a compact schema with no tools, and only one correction is allowed. A complete high-confidence application plan prevents the correction failure from blocking a scoped result.
- [The currently authorized `qwen-plus` profile does not enforce JSON Schema, while the strict-capable `qwen3.7-plus` profile returns HTTP 403 for this workspace] → Query shape uses JSON Object transport plus local strict decoding/semantic validation; malformed or unavailable decisions cannot execute data access. A request-boundary regression test and controlled DEBUG acceptance cover the fallback. Other turn types remain on their established profile.
- [Model wording may name a valid dimension but an invented or incomplete condition] → Validation requires original-query span ownership plus snapshot resolution; invalid conditions never reach Serving execution.
- [Snapshot loading occurs before ordinary planning] → It is a single existing options read, reused to initialize the resolver and registry; no second snapshot may be loaded for the same request.
- [A deterministic fallback could overrule the model] → It can happen only with a complete, non-ambiguous evidence-to-plan mapping, is visible in bounded audit/DEBUG metadata, and never expands the requested scope.
- [Schema/migration rollout may encounter mixed versions] → New audit columns are nullable/defaulted during rollout; code treats absent/unknown historical values as `not_attempted`. The user-facing request flow does not read these fields.
- [Independent curves can be misread as intersections] → The delivery stage receives a fixed limitation marker and is covered by response-level tests; no intersected history is fabricated.

## Migration Plan

1. Land the additive audit migration and route enums with read/write compatibility, plus contract/provider/unit tests before enabling the runner branch.
2. Deploy the runner and Qwen adapter together. Every production trend Provider implements `QueryShapeProvider`; startup/configuration tests reject a missing capability rather than falling back around the required AI query-shape phase.
3. Run DEBUG acceptance for the previously failing backend-technology request, a plain single-technology request, a rule-miss valid cross request, and a correction-timeout fallback. Inspect only the bounded route fields and permitted DEBUG trace metadata.
4. Roll back application code if needed; the additive audit columns remain harmless and are ignored by the previous binary. Do not roll back by deleting audit data or schema.
