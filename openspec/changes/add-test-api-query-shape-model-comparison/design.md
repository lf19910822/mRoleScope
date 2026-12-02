# Design

## Context

The test API's existing DEBUG endpoint is already restricted to an explicitly
enabled, loopback-only or exact trusted-source request and runs with the
application-owned Qwen provider. Query-shape calls currently always select
`qwen-plus`. Reading the runtime key to make an out-of-band provider call is
not permitted.

## Goals / Non-Goals

**Goals:**

- Compare a fixed Qwen Flash candidate against the existing Plus query-shape
  baseline through the real isolated test API.
- Make the per-run model choice observable using bounded diagnostics only.
- Preserve ordinary API behavior and the default test DEBUG path.

**Non-Goals:**

- Change the production model, add a general model-routing facility, or permit
  arbitrary model identifiers.
- Compare tool planning, final delivery, data retrieval, or response prose.
- Persist prompt/model bodies or add a database migration.

## Decisions

### Fixed selector on the existing DEBUG request

The DEBUG JSON request gains an optional `query_shape_model` field. The HTTP
boundary validates it against exactly `qwen-plus` and `qwen3.7-flash` before
the runner starts. A missing value becomes `qwen-plus`; invalid values receive
the same bounded invalid-request response as malformed DEBUG input.

This reuses the currently protected test-only transport rather than adding a
runtime environment variable, a remote helper command, or an endpoint that
can choose arbitrary models.

### Context-scoped override limited to query-shape turns

The selected model travels in a request context owned by the DEBUG handler.
The Qwen provider reads it only when constructing its query-shape initial or
correction request; all other provider methods retain their current fixed
`qwen-plus` profiles. Normal trend requests never add this context and thus
cannot select Flash.

The Plus baseline retains its authorized JSON Object profile. Flash uses the
same application-owned query-shape contract as a strict JSON Schema, with no
tools and no `max_tokens`. This isolates the claimed schema benefit: local
strict decoding remains required in both arms, while only the Flash arm is
provider-constrained against closed-schema omissions or aliases.

An alternative of switching the provider's model field would risk leaking the
candidate into tool planning and concurrent requests. A process environment
switch would require mutable remote runtime configuration and a service
recreation for each comparison.

### Bounded comparison evidence

Query-shape DEBUG lifecycle records receive a fixed model-name field. The
real-run harness filters all events to structural request properties and
bounded lifecycle/status/usage metadata before writing the verification
record. Raw DEBUG bodies remain neither printed nor stored by the comparison
workflow.

The alternative of inferring the model from raw provider request bodies would
make the comparison depend on operator access to prompts and responses.

## Risks / Trade-offs

- [Flash is entitled in the console but rejected at inference time] → Run the
  request through the test API and record its HTTP/status outcome; do not
  change the default model.
- [Flash has lower decision quality despite valid schema] → Use ordinary,
  confirmed-cross, and correction cases; compare contract pass, correction,
  route and latency before considering a production proposal.
- [DEBUG data leakage] → Validate a closed selector before execution, add only
  a safe model identifier to lifecycle events, and filter acceptance output.
- [Concurrent DEBUG requests] → Keep selection in the request context, not a
  mutable provider field.

## Migration Plan

1. Add failing boundary and provider tests, then implement the closed selector
   and bounded event field.
2. Deploy only the reviewed API image through `--deploy-test-api`; enable DEBUG
   with the existing controlled toggle.
3. Run the fixed synthetic question set once per approved model and save a
   bounded verification table.
4. Disable DEBUG after acceptance. Rollback is an API test deployment to the
   prior image; no schema or runtime-secret changes are involved.
