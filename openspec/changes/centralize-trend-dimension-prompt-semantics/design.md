# Design

## Context

See [proposal.md](proposal.md) for motivation and [the capability spec](specs/trend-dimension-prompt-composition/spec.md) for required behavior. Today `trend.query-route`, `trend.cross-scope`, and planning/finalization are separate provider requests. Planning carries a detailed dimension explanation, cross-scope carries a shorter divergent copy, and routing has none. The existing prompt-library parity test compares each document code block to independently maintained runtime strings, which prevents accidental edits but cannot prevent semantic duplication.

## Goals / Non-Goals

**Goals:**

- Give every dimension-deciding turn the same complete semantic definitions.
- Make the v2 prompt library the human-authored source, then project its shared fragment into a compiled runtime asset.
- Keep role policy local: shared semantics explain dimensions; route, scope, and planning remain independently constrained.
- Fail fast in unit tests when the source fragment, runtime projection, target prompt composition, or allowed-dimension contracts drift.

**Non-Goals:**

- Do not add a model-facing dimension-discovery tool, permit tools in route/scope turns, or expose formal value catalogs in the shared fragment.
- Do not make prompt text the authority for schemas, formal-value grounding, cross statistics, execution policy, or model selection.
- Do not change model profiles, token budgets, public APIs, data models, benchmark scores, or deployment behavior in this change.

## Decisions

### 1. Use one server-expanded static fragment, not a model tool

The implementation will create a versioned `dimension-semantics-v1` fragment with all four permitted dimensions, semantic examples, and the common anti-guessing rule. The server expands the fragment into each target system message before sending it to the provider; the model never receives a symbolic reference that it would need to resolve.

The fragment is stable policy, while formal values, aliases, and technical categories remain dynamic catalog facts obtained only through existing planning tools.

Alternative: a `get_dimension_definitions` tool. Rejected because the strict route contract deliberately disallows tool calls, the route needs these definitions before it can choose a workflow, and an extra round trip increases latency and failure surface without providing dynamic facts.

### 2. Make the v2 library source-authored and generate a compiled projection

The v2 library will contain one explicitly identified, machine-extractable `dimension-semantics-v1` block. A repository-local generation step will derive a checked-in embedded runtime text asset from that block; runtime code embeds only the generated asset and never opens documentation at request time. Verification will fail when the generated asset differs from the documented source.

The document's route, cross-scope, and planning sections will refer to the shared fragment with an explicit include marker. Prompt-library verification will resolve that marker before comparing each documented target prompt to the actual system message. This preserves readable review material without duplicating the fragment in each role section.

Alternative: keep a Go string as the source and duplicate it into documentation. Rejected because it retains two independent authoring locations and makes prompt review less trustworthy. Alternative: load Markdown at API runtime. Rejected because release images need not ship development documentation and runtime behavior must not depend on a repository path.

### 3. Preserve role-specific prompt assembly

The shared fragment will be a small deep module with one rendering interface. Query routing appends only its route decision rules; cross-scope appends its `filters`/`group_by` and user-term constraints; planning/finalization appends catalog, tool, and Draft rules. Existing provider calls keep their strict response schemas and tool availability exactly as before.

The shared fragment will not be injected into service classification, draft explanation, cross insight, or assistant reply because those roles do not make dimension-selection decisions. This avoids token growth and prevents unrelated roles from acquiring misleading authority.

Alternative: prepend the fragment to every AI turn. Rejected because it adds repeated input cost and blurs responsibility without improving any non-dimension role.

### 4. Check semantic coverage against contracts, not prose alone

The extractable fragment metadata will identify its four dimension IDs. A deterministic test will compare that set with the dimension enums accepted by the route/scope and trend-Draft contracts. Composition tests will assert each target resolved prompt contains the fragment once, no route prompt includes tool or execution policy, and the v2 document resolves to those same messages.

Alternative: only snapshot the final prompts. Rejected because a snapshot can pass even when a newly supported schema dimension was omitted from the shared definition.

## Risks / Trade-offs

- [Markdown extraction becomes fragile] → Use stable, unique markers and a small parser with malformed/missing/duplicate marker tests.
- [Generated asset is stale] → Commit it, verify it against the document in tests, and provide one deterministic generation command.
- [Prompt grows enough to affect Flash latency or cost] → Limit the fragment to semantic definitions and shared anti-guessing rules; keep role-specific policy outside it. This change makes no quality or cost claim until a separately authorized evaluation.
- [A future dimension is added only to one contract] → Set-comparison tests fail before release.

## Migration Plan

1. Add the identified canonical fragment and include markers to the v2 prompt library; generate the runtime asset.
2. Replace duplicated route/scope/planning prompt text with composition around the embedded fragment, retaining existing role policy and provider contracts.
3. Add generation, extraction, schema-alignment, prompt-composition, and document/runtime parity tests using no external model calls.
4. Run focused and package tests, formatting, build, diff check, and strict OpenSpec validation. No database migration, rollout, or deployment is required; rollback is a normal source revert.
