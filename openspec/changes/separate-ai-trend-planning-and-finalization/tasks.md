# Tasks

## 1. Lock the protocol with red tests

- [x] 1.1 Add failing orchestrator tests proving that guidance-only requests skip trend planning and mixed/trend requests enter planning first; verify the affected `internal/aitrend` test package fails before implementation.
- [x] 1.2 Add failing sequence tests for a trend planner that returns an incomplete final-looking envelope, an empty result, and tools plus a structured final payload; verify each is recorded as a bounded planning failure, never as guidance or final delivery.
- [x] 1.3 Add failing sequence tests proving successful trend-data evidence is required before final delivery, including tool-budget/tool-failure exhaustion without evidence; verify no successful draft is emitted on those terminal paths.
- [x] 1.4 Add failing final-delivery tests for a complete trend Intent, missing `trend_intent`, and unexpected tool calls; verify final delivery accepts only the complete Agent response path.

## 2. Split the internal provider contracts

- [x] 2.1 Introduce mutually exclusive planning and final-delivery turn types/interfaces, migrate provider metadata/error propagation, and remove the ambiguous optional Intent/tool-call result from active call paths; verify new type-level and provider unit tests compile and pass.
- [x] 2.2 Implement the Qwen planning adapter as tool-capable message protocol only, including detection of structured final Agent payloads in planning responses; verify request-shape tests assert tools are present and strict final schema is absent.
- [x] 2.3 Implement the Qwen final-delivery adapter as strict, service-tag-specialized Agent response only; verify request-shape tests assert the trend schema requires `trend_intent` and no tools are offered.
- [x] 2.4 Migrate the cross-application provider, scripted providers, runner fixtures, and end-to-end test doubles to the two contracts; verify their existing focused tests pass without relying on the former phase-control boolean.

## 3. Implement the orchestrator state machine and diagnostics

- [x] 3.1 Route server-owned guidance classifications directly to final delivery and trend/mixed classifications through planning, evidence, then final delivery; verify all red phase-sequence tests turn green.
- [x] 3.2 Enforce planning and final-delivery correction boundaries, existing timeout/tool budgets, and no-evidence terminal behavior; verify invalid planning output never executes as final output and invalid final output never executes tools.
- [x] 3.3 Tag validation/DEBUG diagnostics with the failed phase while preserving existing public Draft and NDJSON event contracts and redaction boundaries; verify diagnostic tests expose no raw provider payload, JD content, or internal protocol detail to user-facing output.
- [x] 3.4 Remove obsolete mixed-turn branches and update nearby contract comments/documentation; verify `rg` finds no active orchestrator path that treats one provider result as both executable tools and a final Agent response.

## 4. Regression verification

- [x] 4.1 Run formatting and the focused AI trend unit, runner, provider, and end-to-end tests; verify all pass and record any intentionally skipped database-dependent suite.
- [x] 4.2 Run the repository's applicable full Go test, static-check/build commands, `git diff --check`, and `openspec validate separate-ai-trend-planning-and-finalization --strict`; verify every command succeeds.
- [x] 4.3 Run the existing local DEBUG/fixture regression for “哪些数据库正在被使用？” and inspect the audit sequence; verify it is `trend classification → planning/tool evidence → final delivery`, with no guidance fallback.

## Workflow follow-up

- After explicit release authorization, deploy the reviewed revision only to the test API and repeat the DEBUG audit against the real provider before considering production release.
- Archive this change after implementation, review, and required test-environment acceptance are complete.
