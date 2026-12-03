# Spec Delta

## Purpose

让正常趋势请求可在受控运行时选择路由与交叉范围节点的模型，同时防止该选择扩散到其他 Agent 回合或由终端用户操控。

## ADDED Requirements

### Requirement: Normal query-shape role bindings are closed

The system SHALL resolve normal trend route and cross-scope turns from the
approved `trend.query-route` and `trend.cross-scope` model-profile bindings.
An absent, unknown, or incompatible binding MUST prevent the trend service from
starting with an arbitrary model selection.

#### Scenario: Shared approved bindings
- **WHEN** normal query-shape roles share one approved compatible profile
- **THEN** route and cross-scope turns use that profile while other Agent roles retain their own bindings

#### Scenario: A candidate profile is bound for isolated evaluation
- **WHEN** an operator changes only the two reviewed query-shape role bindings to an approved compatible candidate profile
- **THEN** normal classified trend requests use that profile only for route and cross-scope extraction

#### Scenario: An unsupported profile is bound
- **WHEN** runtime configuration binds either query-shape role to an absent or incompatible profile
- **THEN** service initialization fails safely before handling trend requests

### Requirement: Query-shape model selection does not broaden model authority

The selected query-shape model SHALL receive only the existing route or
cross-scope contracts. Service classification, tool planning, insight
selection, final delivery, and public request payloads SHALL remain bound to
their established behavior and MUST NOT accept an end-user model selector.

#### Scenario: Candidate profile handles a cross request
- **WHEN** a candidate profile is selected through the two role bindings and a classified request requires cross statistics
- **THEN** only the route and scope turns use that profile and all application-owned execution fields remain absent from model input and output

#### Scenario: A public request tries to select a model
- **WHEN** an ordinary public trend request includes a model-selection field
- **THEN** the request does not alter the configured query-shape model
