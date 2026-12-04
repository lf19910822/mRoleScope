# Design

## Context

See [proposal.md](proposal.md) for motivation and the accompanying
`query-shape-fallback-safety` specification for required behavior. The current
evidence predicate treats more than one positive value in one dimension as a
reason to require cross statistics. Consequently, a request such as “compare
Go and Python” reaches the application fallback even though it provides no
separate grouping role. The route-correction evidence builder then cannot form
the required filter/group pair and records a misleading `failed` outcome.

## Goals / Non-Goals

**Goals:**

- Make the application fallback recognize only a complete confirmed
  filter-to-different-group relation.
- Preserve the bounded one-correction and snapshot-validated fallback for
  genuine cross requests.
- Give the route model a concise, reviewed semantic distinction that reduces
  direct `cross` choices for ordinary multi-value comparisons.

**Non-Goals:**

- Do not change public API payloads, cross-statistics capabilities, historical
  intersection support, model bindings, or the number of permitted rechecks.
- Do not use prompt text as the validation or execution safety boundary.
- Do not synchronize the document candidate into runtime prompt constants
  until the user has reviewed that candidate.

## Decisions

### 1. Define fallback eligibility from roles, not mention count

The high-confidence application candidate will be eligible only when each
statistics clause that contributes to fallback has a non-empty user-confirmed
grouping dimension, one or more positive formal mentions, and at least one
positive mention whose dimension differs from the grouping dimension. Existing
formal grounding, ambiguity checks, relationship validation, and execution
limits remain required.

This replaces mention-count inference because two values in one dimension are
an ordinary comparison/list, not evidence of filtering one dimension and
grouping another. It also ensures correction evidence can always contain both
required semantic roles.

Alternative: let the route model decide all ordinary cases. Rejected because a
model may fail, time out, or emit `cross`; execution safety cannot depend on
that outcome.

### 2. Recognize a narrow, proven-ordinary recovery case

The runner will separately recognize a clause as proven ordinary when it has
no confirmed grouping role and all positive formal mentions belong to exactly
one dimension. If an AI-selected cross route then supplies an invalid scope,
the runner may discard that scope and continue ordinary planning only for this
proven-ordinary case. Other invalid cross scopes remain constrained failures;
they must not be broadened into ordinary/global planning.

This covers a model mistaking “Shanghai and Beijing trends” for a cross query
without weakening the existing safety behavior for unresolved or genuinely
cross-dimensional user conditions.

Alternative: always recover from invalid AI cross scope as ordinary. Rejected
because an unknown project or unsupported cross-dimensional union could then
silently lose a user condition.

### 3. Exercise the trend-runner transition seam first

Regression tests will use the classified `TrendRunner` seam with its controlled
provider and formal snapshot. They will assert observable route outcome,
correction count, absence of cross statistics/scope calls, and continuation to
ordinary planning for technology, project, and location comparisons. A genuine
job-family-to-technology request will remain the positive control for exactly
one correction plus validated fallback.

The lower-level evidence predicate will receive focused tests only to isolate
the eligibility rule; runner tests remain the primary behavior contract.

Alternative: test only the predicate. Rejected because it would not prove that
the runner avoids the correction and application-fallback branches seen in the
real trace.

### 4. Document a compact route-prompt clarification before runtime adoption

The v2 prompt library will add one dimension-semantic block and short positive
examples: Go/Python, Shanghai/Beijing, and two projects are `ordinary`; a
confirmed backend filter plus a technology grouping is `cross`. The text will
not enumerate formal values, execution policy, or schemas already enforced by
the provider.

This document update is a reviewed candidate. It is intentionally separate
from this server-side correctness repair; no runtime constant changes until
user approval verifies prompt-library parity.

## Risks / Trade-offs

- [Legitimate cross wording lacks a recognized grouping phrase] → It remains
  model-routable and can be validated through the normal semantic scope path;
  only deterministic fallback requires complete evidence.
- [A prompt example overfits Flash] → Examples use dimension patterns already
  present in the benchmark and do not alter server validation; rerun the full
  benchmark after any runtime prompt adoption.
- [Existing audit consumers interpret `failed` as provider failure] → The
  change prevents synthetic failures for same-dimension ordinary traffic; it
  does not alter the meaning of genuine provider failures.

## Migration Plan

1. Add runner-level regression tests and focused eligibility tests; verify they
   fail on the current behavior.
2. Implement the minimal eligibility change and verify the ordinary cases stay
   ordinary while the verified genuine-cross fallback still works.
3. Add the reviewed prompt candidate to the v2 library without changing runtime
   constants.
4. Run focused and package tests, formatting, diff checks, and strict OpenSpec
   validation. No deployment is part of this change.
