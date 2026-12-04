# Proposal

## Why

The four trend dimensions have drifted into separately maintained prompt text: planning and cross-scope describe them differently, while query routing receives no definition at all. Because these are independent model turns, a route model cannot rely on a later prompt to infer the difference between a same-dimension comparison and a cross-dimensional request.

## What Changes

- Introduce a versioned `dimension-semantics-v1` shared prompt fragment containing the four supported dimensions, representative examples, and the common rule that examples are not formal values or aliases.
- Have the server compose that same resolved fragment into the system prompts for query routing, cross-scope, and planning/finalization; retain role-specific instructions outside the fragment.
- Make the v2 prompt library the reviewable canonical text, with a controlled runtime projection and tests that detect document/runtime or enum/fragment drift.
- Add prompt-composition tests that prove each target role receives exactly the intended shared fragment and no route turn gains a tool or execution authority.
- Keep provider-native strict Schemas, formal-value grounding, tool policy, cross-statistics validation, model bindings, and public API payloads unchanged.

## Capabilities

### New Capabilities

- `trend-dimension-prompt-composition`: Compose one authoritative, versioned dimension-semantics fragment into every trend-agent role that needs to classify, scope, or plan dimension semantics.

### Modified Capabilities

- None.

## Impact

- Affected implementation: `internal/aitrend` prompt composition, embedded prompt assets, and prompt-parity tests.
- Affected documentation: `Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md`.
- No database, Serving API, frontend, model registry, paid evaluation, deployment, or runtime tool interface change is in scope.
