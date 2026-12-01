# Design

## Conditional outer Agent contract

`trend_intent` remains optional in the base Agent Schema because pure guidance
responses intentionally omit it. Qwen rejects the JSON Schema array keywords
needed to express the generic “response_modes contains trend” condition.
Instead, the provider SHALL derive the final-response Schema from the
server-owned `ServiceTags`: when they contain `trend`, the derived Schema adds
`trend_intent` to the root required fields and requires it to be an object;
guidance-only requests use the unchanged base Schema. Local
`ValidateAgentResponse` remains the defense in depth for all callers and
legacy payloads.

The provider submits this mode-specialized strict Agent schema whenever a turn
is expected to produce the final JSON. Tool-discovery turns retain the
compatible message format because some Qwen-compatible endpoints reject
`response_format` with assistant/tool history. This fixes the final-response
constraint without changing the public Draft contract.

## Provider recovery

The Qwen adapter will keep tool calls when content is present instead of returning `invalid_combination`. On the initial no-history turn, non-JSON or unsupported Agent-shaped content becomes a bounded guidance Agent response. Once tool history exists, strict final Intent validation remains unchanged.

## Orchestrator recovery

If the initial tool session still returns a contract error without any tool history, the orchestrator may return a guidance-only Agent response. This is limited to the initial turn so malformed final trend Intents after real tool evidence remain visible as semantic failures.

The recovery branch must additionally require that the server-owned
`ServiceTags` do not contain `trend`. If they do, the existing correction path
emits a validation event, feeds the bounded contract error into the next model
turn, and consumes one of the normal AI correction attempts. Exhaustion remains
a contract failure rather than a fabricated guidance success.

For a trend correction before any summary evidence exists, the correction
prompt must direct the model to call the appropriate safe discovery or summary
tool. It must not demand a final JSON Intent before the required evidence is
available. Once evidence exists, the existing final-schema turn constrains the
completed Agent envelope.

This preserves the historical recovery for greetings, unclear requests, and
other guidance-only classifications. It deliberately does not reinterpret an
incomplete trend result as a user request for help.

## TDD seams

- Qwen provider test for tool call plus incidental content.
- Qwen provider test for initial plain-text guidance fallback.
- Agent-schema contract test covering the conditional trend Intent requirement
  and the valid guidance-only branch.
- Orchestrator test that a trend-classified incomplete response emits
  validation and retries to a valid Draft path.
- Provider request test that an initial trend-contract correction preserves
  tools and asks for evidence rather than prematurely demanding final JSON.
- Orchestrator regression test that a guidance-classified invalid initial
  response still safely falls back.
