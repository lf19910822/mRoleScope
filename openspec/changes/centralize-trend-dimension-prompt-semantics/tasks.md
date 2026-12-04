# Tasks

## 1. Reviewable source fragment

- [x] 1.1 Add one explicitly identified `dimension-semantics-v1` source block and include markers to the v2 prompt library; keep the route, scope, and planning role rules outside that block, and verify the candidate contains all four dimensions plus no formal-value or execution authority.
- [x] 1.2 Review the v2 shared-fragment candidate with the user before changing any runtime prompt, generated asset, Schema, model binding, or deployment; record approval in this change before proceeding. (Approved by user on 2026-12-04.)

## 2. Deterministic projection and composition

- [x] 2.1 Add a repository-local deterministic generator that projects the reviewed v2 source block to a checked-in embedded runtime asset; verify missing, duplicate, malformed, and stale source/projection cases fail without contacting a model.
- [x] 2.2 Refactor route, cross-scope, and planning/finalization system-message construction to compose the embedded fragment exactly once with their existing role rules; verify request-payload tests retain strict response schemas and route/scope turns retain no tools or execution policy.
- [x] 2.3 Remove the duplicated dimension prose from role-specific assets after composition is in place; verify service classification, draft explanation, cross insight, and assistant reply do not receive the fragment.

## 3. Contract and document integrity

- [x] 3.1 Add composition tests proving the resolved route, cross-scope, planning, and finalization prompts each contain the same fragment exactly once and preserve their distinct role constraints.
- [x] 3.2 Add deterministic alignment tests comparing the source fragment's declared dimensions with the dimensions accepted by the relevant strict schemas and trend-Draft contract; verify any mismatch fails.
- [x] 3.3 Update v2 prompt-library parity verification to resolve include markers before comparing rendered prompts with runtime output; verify the library remains the reviewable source and no source-text copy exists in another role block.

## 4. Verification

- [x] 4.1 Run formatting, the focused prompt-generation/composition tests, `go test ./internal/aitrend`, `go build ./cmd/api`, `git diff --check`, and `openspec validate centralize-trend-dimension-prompt-semantics --strict`; record that no paid model evaluation, database integration, or deployment is part of this change. (No paid model evaluation, database integration, or deployment was run.)

## Workflow follow-up

- After implementation and review requirements are satisfied, archive the change through the OpenSpec archive workflow.
