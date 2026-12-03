# Tasks

## 1. Closed model-profile registry and runtime configuration

- [x] 1.1 Write failing unit tests for the versioned profile document covering canonical identity, duplicate/missing bindings, malformed fields, non-positive bounds/prices, unsupported providers, and required-capability rejection; verify with `go test ./internal/aimodel`.
- [x] 1.2 Implement `internal/aimodel` registry, immutable profile snapshot, role resolver, capability checks, and canonical non-secret digest; verify all registry tests pass and no type accepts credentials or provider URLs.
- [x] 1.3 Load the registry only from the root-owned runtime configuration at API, Worker, and evaluator startup, failing closed for each process's required role bindings; verify startup tests cover a valid configuration and an absent/invalid referenced binding without making a provider call.
- [x] 1.4 Add a non-secret documented profile-document example and deployment preflight validation for the Compose services that make model calls; verify the preflight accepts the reviewed example, rejects an invalid document without printing secrets, and `docker compose config` remains valid.

## 2. Online trend role bindings

- [x] 2.1 Add failing provider/runner tests that assert classifier, query-route, cross-scope, planning, finalization, draft explanation, cross-insight, and assistant-reply each use their resolved role profile while retaining their existing schema, tool, and output limits; verify focused `internal/aitrend` tests fail before the refactor.
- [x] 2.2 Refactor `QwenIntentProvider`, trend runner construction, and every online trend call site to resolve a compatible profile instead of a literal model; verify the focused tests pass with shared and distinct query-shape profiles and no online role falls back to a raw model name.
- [x] 2.3 Replace the query-shape raw-model context switch with a validated, DEBUG-only approved profile override limited to query-route and cross-scope; verify normal public request input cannot change a binding and an authorized DEBUG trace records only safe profile identity.
- [x] 2.4 Extend bounded online audit/debug metadata with profile ID, version, model ID, or stable digest while retaining redaction; verify audit/debug tests contain the resolved identity but no credentials, provider headers, prompts, JD content, or unbounded provider output.

## 3. JD-analysis profile snapshots, budget, and lifecycle gates

- [x] 3.1 Add repository tests for creating a candidate from a profile snapshot, pricing/usage accounting from that frozen snapshot, model-neutral review/release eligibility, and reads of legacy rows without profile metadata; verify the focused JD-analysis tests fail before database and repository changes.
- [x] 3.2 Add a reversible, additive migration for `ai_analysis_configurations` profile ID/version/digest fields and immutable/lifecycle trigger changes; verify migration up/down checks and schema tests preserve existing rows without a data rewrite.
- [x] 3.3 Refactor JD Qwen client construction, request-limit validation, and pricing/budget snapshots to consume approved profiles; verify a compatible non-Plus profile can prepare a candidate and an incompatible/unknown selection fails before any JD is sent to a provider.
- [x] 3.4 Replace literal Plus/Flash checks in controlled trial, audit, expansion, review, release, Worker command wiring, and repository SQL with frozen approved-profile identity/status gates; verify focused tests cover preparation, reservation, usage reconciliation, output audit, publication, and historical read behavior.
- [x] 3.5 Document the controlled Worker profile-selection and rollback procedure without exposing runtime values; verify each documented command/configuration name matches the Worker and deployment interfaces.

## 4. Explicit evaluator profile selection

- [x] 4.1 Add evaluator tests for fixture execution without a profile, rejection of real-provider execution without an approved profile, resolved-role capability validation, profile-specific contract failure, and distinct artifact identities for two profiles; verify `go test ./cmd/ai-evaluation/...` fails before implementation.
- [x] 4.2 Implement controlled evaluator profile selection, per-run resolver construction, and bounded profile identity in version/run/trace artifacts; verify the evaluator tests pass and it never defaults or retries through another profile.
- [x] 4.3 Update evaluator documentation and controlled Compose invocation to require an approved profile only for real-provider runs; verify fixture runs remain unchanged and configuration validation rejects a raw model ID or provider URL.

## 5. Integration verification and dependent-plan reconciliation

- [x] 5.1 Add integration/startup coverage for a reviewed all-roles current-profile configuration and a rejected incompatible binding; verify no public HTTP request, query parameter, or persisted user state can select a profile.
- [x] 5.2 Search and remove live fixed-model guards from online, Worker, evaluator, migration, and deployment paths, retaining only audited legacy-history handling and explicit test fixtures; verify a documented `rg` allowlist explains every remaining `qwen-plus`/Flash literal.
- [x] 5.3 Run `gofmt -w` on changed Go files, `go test ./...`, `git diff --check`, and database-backed migration/repository tests when `TEST_DATABASE_URL` is configured; record any unavailable real-database check as skipped rather than passed.
- [x] 5.4 Update `add-query-shape-flash-benchmark-gate` planning artifacts before that change is implemented, replacing its raw model environment selection with this registry's approved query-shape role bindings; verify its proposal/design/tasks contain no competing model-selection mechanism.

## Workflow follow-up

- Apply this architecture change only after review of the profile-document schema and additive migration.
- Run `openspec validate decouple-server-ai-model-profiles --strict` and archive the change only after implementation and verification tasks are complete.
