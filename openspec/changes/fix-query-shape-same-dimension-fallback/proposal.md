# Proposal

## Why

The query-shape benchmark found that ordinary requests comparing multiple
values of one dimension—such as Go versus Python—were converted into
`application_fallback` cross-statistics runs. This occurs after a valid
ordinary route and affects both Flash and Plus, so prompt wording alone cannot
prevent it. It can make a normal comparison leave its intended planner path.

## What Changes

- Restrict application-owned high-confidence cross fallback to a complete,
  user-confirmed relation containing at least one positive filter and one
  different grouping dimension.
- Keep same-dimension multi-value comparisons and rankings on the ordinary
  trend path, without requesting a correction or creating cross statistics;
  this also safely recovers when a model directly selects `cross` but its
  semantic scope is invalid.
- Preserve the existing single correction and validated fallback for genuine
  cross requests such as job-family filtered technology rankings.
- Add runner-level regression coverage for technology, project, and location
  comparisons, plus a positive genuine-cross control.
- Add a reviewed `trend.query-route` prompt clarification to the v2 prompt
  library: same-dimension multi-value comparison is `ordinary`; `cross`
  requires a user-confirmed filter dimension and a different grouping
  dimension. Runtime prompt synchronization remains a separately reviewed
  follow-up.

## Capabilities

### New Capabilities

- `query-shape-fallback-safety`: classified trend requests use application
  cross fallback only for a fully confirmed cross-dimensional scope and never
  for a same-dimension comparison.

### Modified Capabilities

- None.

## Impact

- Affected backend: `internal/aitrend` cross-scope evidence and the trend
  runner's route/correction transition.
- Affected developer documentation:
  `Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md`.
- No public API, database schema, model registry, deployment, or Serving data
  change.
