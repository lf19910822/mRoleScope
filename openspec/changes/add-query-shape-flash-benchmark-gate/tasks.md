# Tasks

## 1. Validate registry-managed query-shape bindings

- [x] 1.1 Add failing unit tests for approved shared and distinct `trend.query-route`/`trend.cross-scope` role bindings, including rejection of an absent or incompatible binding before API trend-service initialization; verify focused config and aitrend tests fail before implementation and pass after it.
- [x] 1.2 Use the registry's role resolver as the only normal selection mechanism for route and cross-scope calls; verify classifier, tool planning, insight, final delivery, public request data, and persisted user state cannot change those bindings.
- [x] 1.3 Preserve the controlled DEBUG-only approved-profile override for the two query-shape roles and add coverage that traces report safe resolved profile identity only; verify `go test ./internal/aitrend ./internal/httpserver` passes.
- [x] 1.4 Verify reviewed remote-development API Compose configuration supplies the single registry document without exposing a separate model-selection variable to any service; verify the relevant Compose checker and shell tests pass.

## 2. Derive cross-ranking policy from verified wording

- [x] 2.1 Add regression tests showing a semantic `CrossScopeProposal` preserves formal filters/grouping and yields application-owned numbered, single-result, default, `全部`, and `所有` ranking plans; verify the unrestricted cases fail through the current compatibility adapter before its replacement and pass afterward.
- [x] 2.2 Replace the semantic-proposal compatibility round trip through `QueryShapeDecision` with direct formal scope grounding that reuses clause-match, completeness, grouping-conflict, and statistics checks but creates no model-controlled execution field; verify missing or broadened formal conditions remain rejected.
- [x] 2.3 Retain strict positive-limit validation for retired execution-bearing query-shape payloads and prove unrestricted user wording still reaches the existing result/curve caps; verify `go test ./internal/aitrend` passes.

## 3. Publish the Flash replacement benchmark

- [x] 3.1 Capture a bounded, read-only formal-value snapshot from the isolated test Serving source (or its equivalent frozen evaluation fixture), recording capture time/source/version, coverage counts, and project/technology/job-family/location/category IDs and labels used by the cases; verify the snapshot contains no JD body, credentials, personal data, or provider response content.
- [x] 3.2 Create `Docs/开发指导/AI评测/benchmarks/v2_20261202/` developer benchmark documentation with exactly 12 ordinary, 12 valid-cross, and 6 boundary question cards; verify every card states its purpose, input fields, expected route, semantic scope or safe outcome, correct reasoning steps, and referenced snapshot values.
- [x] 3.3 Document the strict schema-transport and safety gates, relaxed 11/12 ordinary and 11/12 cross admission thresholds, complete-miss reporting rule, and no-Plus-substitution rule; verify a reviewer can calculate an unambiguous pass/fail result from one Flash run.
- [x] 3.4 Apply the reviewed v2 `trend.cross-scope` dimension-semantics clarification to the runtime prompt without changing the Schema or execution authority; verify the prompt-document parity test and focused query-shape tests pass, then use that immutable revision for both Flash and Plus. (2026-12-04: `TestPromptLibraryV2MatchesRuntimePrompts` and focused query-shape tests passed.)

## 4. Verify and make the controlled replacement decision

- [x] 4.1 Run formatting, focused package tests, the affected remote Compose checks, `go build ./cmd/api`, and `git diff --check`; record any integration test skipped because `TEST_DATABASE_URL` is unavailable. (2026-12-03: all listed local gates passed; real-database integration tests were not run because no `TEST_DATABASE_URL` was supplied for this task.)
- [x] 4.2 After separately authorized test deployment, run all 30 documented cases against the isolated test API with the reviewed prompt baseline and the candidate profile bound only to query-shape roles; preserve a redacted result record containing profile identity, provider model, contract versions, snapshot ID, timestamp, per-case outcome, and every miss, and verify it is evaluated against the documented gate. (2026-12-04: `flash-v1` and `current-v1` each completed 30 loopback DEBUG runs with 30/30 Langfuse uploads; [result-20261204-flash-v1.md](../../../Docs/开发指导/AI评测/benchmarks/v2_20261202/result-20261204-flash-v1.md) records Flash strict 0 errors, boundary 6/6, ordinary 7/12, and valid-cross 8/12, so the gate failed. The test API shared live Serving data rather than loading the frozen fixture; the result is therefore a valid operational rejection, not a reproducible-fixture admission pass.)
- [x] 4.3 Keep formal production bindings unchanged unless the recorded isolated-test evaluation passes and a later release decision explicitly changes the reviewed registry document; verify rollback restores the preceding registry document with no data migration. (2026-12-04: gate failed; all formal role bindings remain `current-v1`. Only the loopback test API was recreated to make the additional approved `flash-v1` candidate available to DEBUG; no formal service, database, Worker, or Web Edge was recreated.)

## Workflow follow-up

- Review the implementation and the benchmark result before changing any formal-environment runtime configuration.
- Archive the change after implementation, evaluation, and repository review requirements are satisfied.
