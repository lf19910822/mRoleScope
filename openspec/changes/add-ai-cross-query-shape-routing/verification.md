# Controlled DEBUG verification

Date: 2026-12-02

## Scope

The controlled acceptance test runs the real `TrendRunner.RunDebug` pipeline
with a deterministic in-memory provider and formal Serving snapshot fixture.
It does not use a database, external model endpoint, or production audit
store. `RunDebug` intentionally disables aggregate-audit persistence.

The verification record below contains only bounded route facts. It does not
store a user question, model prompt or response, JD content, formal filter
values, SQL, or credentials.

## Executed acceptance

```text
go test ./internal/aitrend -run TestTrendRunnerControlledDebugQueryShapeAcceptance -count=1
```

| Controlled scenario | Query-shape calls | Terminal route | Correction outcome | Planner turns | Scoped result |
| --- | ---: | --- | --- | ---: | --- |
| Natural family-to-technology wording A | 1 | `ai_cross` | `not_needed` | 0 | Application current-statistics execution; no global ranking |
| Natural family-to-technology wording B | 1 | `ai_cross` | `not_needed` | 0 | Application current-statistics execution; no global ranking |
| Ordinary single-technology trend | 1 | `ordinary` | `not_needed` | 2 | No cross-statistics execution |
| Correction timeout | 2 | `application_fallback` | `timed_out` | 0 | Application current-statistics fallback; no global ranking |

The test serializes every dedicated query-shape DEBUG event and rejects source
phrases, formal filter values, prompt/evidence terms, and SQL. It also checks
that the timeout scenario has exactly one correction request and that
application execution is not represented as a model planner turn.
