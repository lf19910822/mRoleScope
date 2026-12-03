# Spec Delta

## Purpose

让在线趋势智能体的每一类模型回合按受控角色绑定解析模型，同时保持工具、严格 Schema、流式回复和用户请求边界的既有安全约束。

## ADDED Requirements

### Requirement: Every online trend model turn resolves an approved role binding

The system SHALL resolve classifier, query-route, cross-scope, planning,
finalization, draft explanation, cross-insight, and assistant-reply turns
through explicit approved role bindings. Roles MAY share a profile, but an
unbound required role MUST prevent its model call rather than use a
hard-coded model fallback.

#### Scenario: All trend roles share one approved profile
- **WHEN** every configured online trend role binds to the same compatible profile
- **THEN** every corresponding provider request uses that profile's model ID

#### Scenario: Query-shape roles use a distinct profile
- **WHEN** query-route and cross-scope roles bind to a compatible profile different from the planner profile
- **THEN** only those query-shape turns use the distinct profile and the other roles retain their own bindings

### Requirement: Role capability requirements remain enforced

The system SHALL require strict structured-output capability for contract
turns, tool-calling capability for planning turns, and the applicable text or
streaming capability for reply turns. Selecting a profile SHALL NOT weaken a
turn's existing schema, tool, token, or application-owned execution boundary.

#### Scenario: A reply-only profile is bound to planning
- **WHEN** runtime configuration assigns a profile without tool-calling capability to a planning role
- **THEN** validation rejects the online trend configuration before it serves that role

#### Scenario: A compatible profile is bound to a route turn
- **WHEN** a strict-schema-compatible profile is selected for query routing
- **THEN** the route request contains only the established route contract and no execution-policy fields

### Requirement: End users cannot select online model bindings

Public trend request bodies, query parameters, and persisted user state SHALL
NOT select a profile or override a role binding. A controlled DEBUG comparison
operation MAY select another approved compatible profile only within its
existing authenticated, isolated test boundary.

#### Scenario: A public trend request carries a profile name
- **WHEN** a normal trend request includes a profile-selection field
- **THEN** it cannot change the profile used by any online role

#### Scenario: An authorized DEBUG comparison selects a profile
- **WHEN** an operator invokes the isolated DEBUG path with an approved compatible comparison profile
- **THEN** the bounded DEBUG trace identifies the selected profile without exposing credentials, prompts, or unrelated model bindings

### Requirement: Resolved online profile identities are observable safely

The system SHALL include the resolved profile identity in existing bounded
debug and audit metadata for model calls, while continuing to redact request
headers, credentials, raw JD data, and unbounded provider responses.

#### Scenario: A model call is recorded during DEBUG
- **WHEN** a controlled DEBUG trace records an online model turn
- **THEN** the trace identifies its approved profile and model identity but contains no provider credential or public model-selection control
