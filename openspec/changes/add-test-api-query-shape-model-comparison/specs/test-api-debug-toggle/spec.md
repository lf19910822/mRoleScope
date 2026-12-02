# Spec Delta

## ADDED Requirements

### Requirement: Controlled DEBUG can select a query-shape comparison model

An enabled, loopback-only or explicitly trusted test-API DEBUG request SHALL accept an optional query-shape model selector. The selector SHALL allow only `qwen-plus` and `qwen3.7-flash`; an omitted selector SHALL use `qwen-plus`. The selection SHALL affect only that request's no-tool query-shape turns. `qwen-plus` SHALL retain JSON Object transport, while `qwen3.7-flash` SHALL use strict JSON Schema transport for the same local contract.

#### Scenario: Flash is selected for one controlled comparison request

- **WHEN** an authorized DEBUG caller supplies `qwen3.7-flash`
- **THEN** the query-shape initial decision and any one permitted correction use `qwen3.7-flash` with strict JSON Schema and without tools or `max_tokens`, while service classification, tool planning, final delivery, and later requests retain their existing `qwen-plus` behavior

#### Scenario: Baseline behavior remains the default

- **WHEN** an authorized DEBUG caller omits the selector
- **THEN** every query-shape turn uses `qwen-plus` and the caller observes the existing DEBUG behavior

### Requirement: Comparison model selection is closed and fails before model traffic

The DEBUG endpoint SHALL reject a selector other than the two approved model identifiers before invoking the trend runner or external model. The selector SHALL not be accepted by normal user-facing trend endpoints or persisted to aggregate trend audit records.

#### Scenario: Unknown comparison model is rejected

- **WHEN** a DEBUG request supplies an unsupported model identifier
- **THEN** the endpoint returns an invalid-request response and performs no model call or trend execution

### Requirement: Comparison diagnostics remain bounded

The DEBUG trace SHALL expose the approved query-shape model identifier with its bounded query-shape lifecycle facts, so an operator can compare model choice, provider status, token usage, route, and correction outcome. The comparison record SHALL NOT include prompts, model response content, JD content, SQL, formal values, or credentials.

#### Scenario: A comparison run completes

- **WHEN** an approved comparison model finishes or fails a query-shape turn
- **THEN** the operator can determine the selected model and bounded outcome without receiving a provider authorization value or model text
