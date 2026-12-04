# Tasks

## 1. Lock down query-shape fallback eligibility

- [x] 1.1 At the classified `TrendRunner` seam, add failing regressions for Go/Python, two-project, and Shanghai/Beijing comparisons; verify each retains ordinary planning, makes no cross-scope/statistics call, requires no correction, and records `ordinary/not_needed`.
- [x] 1.2 Add a failing runner regression in which a location comparison is initially routed `cross` with an invalid Scope; verify the runner safely continues ordinary planning without cross statistics.
- [x] 1.3 Add focused evidence eligibility tests proving a complete backend-job-family to technology grouping remains high-confidence while same-dimension multi-value clauses are not; verify they fail before the implementation change.

## 2. Implement safe routing recovery

- [x] 2.1 Restrict high-confidence application cross plans to complete positive-filter and different-grouping relations; verify the focused evidence tests and ordinary runner regressions pass.
- [x] 2.2 Add the narrow proven-ordinary recovery path for an invalid AI cross Scope, leaving unresolved and genuinely cross-dimensional invalid requests constrained; verify the direct-invalid-Scope runner regression passes and existing cross-scope failure tests remain green.
- [x] 2.3 Re-run genuine backend-to-technology correction/fallback tests to verify one bounded correction and validated application fallback remain available; verify no global ranking is substituted.

## 3. Record the reviewed prompt clarification

- [x] 3.1 Add the compact same-dimension ordinary versus cross distinction and representative examples to `Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md`; verify it adds no formal values, execution fields, or new model authority.
- [x] 3.2 Keep runtime route-prompt constants unchanged pending explicit review of the v2 document; verify prompt parity expectations are not modified to claim an unreviewed runtime change.

## 4. Verify the scoped repair

- [x] 4.1 Run `gofmt` on changed Go files, focused query-shape/runner tests, `go test ./internal/aitrend`, `go build ./cmd/api`, `git diff --check`, and `openspec validate fix-query-shape-same-dimension-fallback --strict`; record any unavailable real-database integration test separately.

## Workflow follow-up

- Review the prompt-library candidate before any runtime prompt synchronization.
- Run the full frozen-snapshot Flash benchmark after the server repair and any separately approved runtime prompt revision.
- Archive the change after implementation and review requirements are satisfied.
