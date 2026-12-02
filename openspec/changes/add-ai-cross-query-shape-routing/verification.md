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

## Remote test-API acceptance

Date: 2026-12-02

The controlled remote acceptance used the test API revision
`ec00eea9b883a337d837417aa07e23b46de9e38c`. DEBUG was enabled only for these
runs and then disabled with the controlled toggle. The test API is loopback
only; no production API, Web Edge, worker, database schema, or public port was
changed by this verification.

Only bounded request-profile, route, tool-name, status, and HTTP-status facts
were inspected. No user question, prompt, model response, JD content, formal
value, SQL, or credential is recorded here.

| Remote scenario | Query-shape profile | Validation / route | Execution result |
| --- | --- | --- | --- |
| Ordinary single-dimension trend | `qwen-plus`, JSON Object, no tools, no `max_tokens`, HTTP 200 | Completed; `ordinary`; no correction | Full run succeeded |
| Confirmed family-to-technology cross statistic | `qwen-plus`, JSON Object, no tools, no `max_tokens`, HTTP 200 | Completed; `ai_cross`; no correction | Application current-statistics operation completed; no global ranking operation; full run succeeded |
