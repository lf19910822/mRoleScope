# Tasks

## 1. Split semantic contracts (TDD)

- [x] 1.1 Write failing public contract tests for a route-only decision and a cross-scope-only proposal, including rejection of statistics, ordering, limits, curve policy, identifiers, SQL, unknown fields, and user terms absent from the question; implement the new versions, strict decoders, and validators; verify `go test ./internal/aitrend -run 'Test.*(QueryRoute|CrossScopeProposal)'`.
- [x] 1.2 Write a failing grounding test proving the application synthesizes the current-effective-job metric, descending order, IDs, curve policy, and user-derived limit after a valid scope; implement the scope-to-evidence adapter without model execution fields; verify `go test ./internal/aitrend -run 'Test.*(CrossScope|Application).*Plan'`.

## 2. Provider contracts and model request profiles (TDD)

- [x] 2.1 Write failing provider seam tests that require route selection before scope selection, prohibit a scope call for ordinary routes, and retain complete token accounting; replace `QueryShapeProvider` and usage adapters with route/scope operations; verify `go test ./internal/aitrend -run 'Test.*(QueryRoute|CrossScope).*Provider'`.
- [x] 2.2 Write failing Qwen HTTP adapter tests for both approved profiles: Flash receives separate strict route and scope schemas with no conditional union, tools, or `max_tokens`; Plus receives corresponding JSON Object requests; implement distinct prompts/schema builders and closed decoding; verify `go test ./internal/aitrend -run 'TestQwen.*(QueryRoute|CrossScope|Planning.*Final)'`.

## 3. Runner safety and diagnostics (TDD)

- [x] 3.1 Write failing Runner tests for ordinary routing, direct cross routing, corrected-to-cross routing, invalid scope with high-confidence fallback, and invalid scope without global substitution; implement the state transitions with no more than one route correction; verify `go test ./internal/aitrend -run 'TestTrendRunner.*(QueryRoute|CrossScope|Fallback)'`.
- [x] 3.2 Write failing DEBUG/audit tests that distinguish route initial, route correction, and scope without model text or fixed execution fields; implement bounded event metadata and preserve existing audit enum compatibility; verify `go test ./internal/aitrend -run 'Test.*(QueryRoute|CrossScope).*Debug|Test.*QueryShape.*Audit'`.

## 4. Integration verification

- [x] 4.1 Update end-to-end contract tests for the existing ordinary and backend-technology scenarios, asserting unchanged public draft/result behavior and no model-supplied execution policy; verify `go test ./internal/aitrend`.
- [x] 4.2 Run formatting, complete backend tests, `git diff --check`, and `openspec validate split-ai-query-shape-contract --strict`; record any test-environment limitation accurately.

## Workflow follow-up

- Do not deploy this change without a separate explicit user authorization.
- After implementation and review, archive the OpenSpec change according to repository workflow.
