# Spec Delta

## Purpose

为 AI 趋势请求定义可验证的规划、取证和最终交付协议，避免模型在尚未取得数据时
把半成品响应误作面向用户的趋势结论或 guidance 回退。

## ADDED Requirements

### Requirement: Server-owned classification selects the conversation phase
The system SHALL use the server-owned service classification to select the
conversation phase. A guidance-only request SHALL enter final delivery directly.
A request classified with `trend` SHALL enter tool planning before final delivery.

#### Scenario: Guidance-only request bypasses planning
- **WHEN** the service classification contains guidance and does not contain trend
- **THEN** the system requests a final Agent response without starting a trend tool-planning turn

#### Scenario: Mixed request starts with trend planning
- **WHEN** the service classification contains trend together with another response mode
- **THEN** the system starts with a trend tool-planning turn and preserves the classified modes for final delivery

### Requirement: Trend planning produces only bounded tool work
Before trend evidence exists, a trend planning turn SHALL produce one or more
allowed tool calls. A final Agent response payload, an empty result, or a result
that combines tool calls with a final Agent payload SHALL be a planning contract
failure and SHALL NOT be delivered as guidance or as a final trend response.

#### Scenario: First turn returns an incomplete final-looking envelope
- **WHEN** a trend planning turn returns response modes but omits `trend_intent`
- **THEN** the system records a planning contract failure, requests a bounded correction, and does not validate it as final delivery

#### Scenario: Planning turn returns no tool work
- **WHEN** a trend planning turn returns neither an allowed tool call nor a final Agent payload
- **THEN** the system records a planning contract failure and never synthesizes a successful guidance response

#### Scenario: Planning turn combines a tool call with final output
- **WHEN** a trend planning turn includes allowed tool calls and a structured final Agent payload
- **THEN** the system rejects the mixed result as a planning contract failure rather than executing it as a completed answer

### Requirement: Trend evidence gates final delivery
The system SHALL enter final trend delivery only after at least one successful
trend-data operation produces usable evidence. If correction, tool, or tool-budget
limits end before evidence is obtained, the system SHALL preserve the bounded
failure outcome and SHALL NOT produce a successful guidance-only or trend draft.

#### Scenario: Evidence enables final delivery
- **WHEN** an allowed trend-data operation succeeds during planning
- **THEN** the system makes a separate final-delivery request using the resulting conversation evidence

#### Scenario: Tool work ends without usable evidence
- **WHEN** all permitted planning corrections or tool work end without successful trend-data evidence
- **THEN** the request ends through the bounded failure path without a fabricated final Agent response

### Requirement: Final trend delivery produces only a complete Agent response
A final-delivery turn for a trend-classified request SHALL produce a complete
Agent response containing a non-null `trend_intent` and SHALL not request tools.
Tool calls in that phase SHALL be treated as a final-delivery contract failure.

#### Scenario: Complete final trend response
- **WHEN** final delivery receives trend evidence and returns a complete trend Agent response
- **THEN** the system validates and uses that response to produce the existing trend draft and stream outcome

#### Scenario: Final delivery attempts more tools
- **WHEN** a final-delivery turn returns one or more tool calls
- **THEN** the system does not execute those calls as part of final delivery and follows the bounded final-delivery failure handling

### Requirement: Provider protocol keeps tool planning and strict final output separate
The provider interaction for trend planning SHALL use the compatible tool-call
protocol without requiring a strict final response schema. The separate final-
delivery interaction SHALL use the final response contract without offering tools.

#### Scenario: Planning request is tool-capable only
- **WHEN** the system requests trend planning from a provider
- **THEN** the request permits the approved trend tools and does not combine them with a strict final response schema

#### Scenario: Final-delivery request is schema-constrained only
- **WHEN** the system requests final trend delivery from a provider
- **THEN** the request constrains the complete final response and does not offer tool calls

### Requirement: Existing public outcomes remain compatible
The separation of internal turns SHALL NOT change the public AI draft request,
final Agent response shape, trend draft schema, or stream-event formats. Auditable
diagnostics SHALL identify whether a protocol failure occurred in planning or
final delivery without exposing internal details to end users.

#### Scenario: Successful trend request remains consumable by the current UI
- **WHEN** a trend request completes with evidence and a valid final response
- **THEN** existing consumers receive the same public draft and stream-event contracts as before

#### Scenario: Protocol failure is auditable but not leaked
- **WHEN** an internal planning or final-delivery contract failure occurs
- **THEN** audit output records the failed phase while the user-facing result does not expose provider payloads or internal contract details
