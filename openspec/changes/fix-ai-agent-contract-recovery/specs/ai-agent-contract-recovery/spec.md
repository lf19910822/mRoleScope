# AI agent contract recovery

## ADDED Requirements

### Requirement: Agent schema conditionally requires a trend Intent
The Agent model schema selected for a server-owned `trend` classification SHALL
require a non-null `trend_intent`. The schema selected for a guidance-only
classification SHALL allow an Intent-free response.

#### Scenario: Trend envelope cannot omit its Intent
- **WHEN** the service classifier determines the request includes `trend`
- **THEN** the final response schema requires a complete `trend_intent`

#### Scenario: Guidance envelope remains Intent-free
- **WHEN** the model produces a pure guidance Agent envelope
- **THEN** it can satisfy the schema without a trend Intent

### Requirement: Recover initial non-structured guidance only for non-trend classifications
When the initial Agent model turn contains no tool calls and cannot be decoded
as a valid Agent response, the orchestrator MUST safely treat it as
guidance-only only when the server-owned service classification does not
contain `trend`.

#### Scenario: Natural-language greeting response
- **WHEN** the initial model turn returns plain text for a guidance query
- **THEN** the request produces a guidance response path instead of ending with an empty semantic failure

#### Scenario: Trend classification retries an incomplete Agent envelope
- **WHEN** the service classifier returns `trend` and the initial Agent envelope omits `trend_intent`
- **THEN** the orchestrator emits a `missing_field` validation for `trend_intent` and requests a corrected model turn
- **THEN** it MUST NOT return a fabricated guidance-only response

#### Scenario: Trend correction is exhausted
- **WHEN** a trend-classified request repeatedly omits or invalidates its trend Intent until the bounded correction limit is exhausted
- **THEN** the request ends with the corresponding contract failure instead of a successful guidance-only result

### Requirement: Preserve tool calls with incidental text
When a model tool turn contains both function calls and incidental textual content, the provider MUST preserve the function calls and the orchestrator MUST continue the bounded tool session.

#### Scenario: Mixed query emits tool call plus explanation
- **WHEN** the model emits a tool call and a short guidance sentence in the same turn
- **THEN** the tool call is executed and the final Agent response determines the response modes

