# Proposal

## Why

The current query-shape contract asks one model response to choose a route and
also reproduce application-owned cross-statistics constants. A controlled
Flash run accepted the strict transport but repeatedly failed local validation
on such a constant, forcing safe application fallback despite recognizing the
cross-query intent.

## What Changes

- Replace the conditional ordinary/cross query-shape document with two
  sequential semantic contracts: a compact route decision, then a cross-scope
  proposal only when that route is `cross`.
- Make the application, rather than the model, construct every fixed
  cross-statistics field: query kind, statistic, ordering, ranking limit,
  curve independence, and internal identifiers.
- Preserve one evidence-based route recheck, formal-snapshot grounding,
  bounded audit/DEBUG metadata, and the safe application fallback for a
  complete high-confidence scope.
- Update the Qwen adapter and DEBUG test selector so both approved model
  profiles use the same split semantic contract; Flash strict-schema requests
  contain no conditional ordinary/cross union.
- **BREAKING (internal only):** replace the `QueryShapeProvider` decision
  interface and its test adapters. The public HTTP and NDJSON contracts do
  not change.

## Capabilities

### New Capabilities

- `ai-trend-query-shape-routing`: safely route a trend request and, only for
  a cross route, obtain semantic filter/group roles that the application
  grounds and executes.

### Modified Capabilities

- None. The repository has no synced main capability for the completed
  query-shape-routing change; this change establishes its durable behavior
  specification.

## Impact

- Affects `internal/aitrend` query-shape contracts, Runner routing, Qwen
  request construction, model test adapters, and bounded DEBUG evidence.
- Does not add Serving tools, database writes, public endpoints, dependencies,
  or a production deployment.
