# Proposal

## Why

The split query-route and cross-scope contracts now let the proposed Flash
profile produce strict-schema output successfully in a real test run, but
normal trend traffic needs a bounded, developer-reviewable decision gate before
changing either of those two role bindings. In addition,
the application intends `全部` / `所有` to mean an unrestricted cross ranking,
but the new scope adapter currently synthesizes a zero limit that the retained
internal validator rejects.

## What Changes

- Make the registry bindings for route and cross-scope the sole normal model
  selection mechanism, while retaining a DEBUG-only approved-profile override
  for those two roles.
- Reconcile unrestricted cross-ranking synthesis with validation so a user
  request containing `全部` or `所有` reaches the application-owned execution
  plan instead of failing an internal compatibility check.
- Add a versioned, developer-facing 30-case Flash replacement benchmark at
  `Docs/开发指导/AI评测/benchmarks/v2_20261202`, including a captured formal
  snapshot, expected semantic contracts, safe outcomes, and one-run admission
  criteria.
- Adopt the reviewed `trend.cross-scope` dimension-semantics clarification
  from `AI趋势智能体提示词-v2.md` as the fixed prompt baseline for both the
  Flash candidate and Plus comparison. It clarifies the four existing
  dimensions without adding formal values, execution fields, or new model
  authority.

## Capabilities

### New Capabilities

- `query-shape-model-selection`: Normal classified trend requests resolve
  approved registry bindings only for route and cross-scope extraction while
  preserving the established bindings for classification, tool planning,
  insight selection, and final delivery.
- `cross-ranking-limit-synthesis`: Application-owned cross execution derives
  limited, single-result, default, and unrestricted ranking behavior from the
  user's wording without model-supplied execution fields.
- `query-shape-flash-benchmark`: Developers can apply one fixed, sufficiently
  broad 30-case benchmark to decide whether a proposed profile may replace the
  current role bindings at the isolated query-shape boundary.

### Modified Capabilities

- None.

## Impact

- Affected backend: `internal/aitrend`, runtime configuration, API startup,
  and controlled evaluation tooling.
- Affected documentation: `Docs/开发指导/AI评测/benchmarks/v2_20261202`.
- No data migration, public API expansion, credential change, or automatic
  production model switch is included.
