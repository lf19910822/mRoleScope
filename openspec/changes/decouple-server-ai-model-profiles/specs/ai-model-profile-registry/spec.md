# Spec Delta

## Purpose

让服务端以根管理的、可版本识别的模型档案接入已批准的模型，既能快速增加或切换模型，又不把供应商连接与能力边界交给请求方。

## ADDED Requirements

### Requirement: Approved model profiles are root-controlled and non-secret

The system SHALL load AI model profiles only from root-controlled runtime
configuration. A profile MUST identify its provider model ID, immutable
profile version, declared capabilities, request-token bounds, and pricing
accounting inputs; it MUST NOT contain credentials or a caller-selectable
provider origin.

#### Scenario: A profile is defined for a new approved model
- **WHEN** an operator adds a valid profile to the root-controlled runtime configuration and recreates the service from the same image
- **THEN** the service can resolve that profile without a business-code change or image rebuild

#### Scenario: A public request supplies a model or endpoint
- **WHEN** an ordinary user request includes a model identifier, profile name, endpoint, or provider URL
- **THEN** it does not create, select, or alter an approved model profile

### Requirement: Profile registry fails closed

The system SHALL reject startup or the affected controlled operation when a
referenced profile is missing, duplicated, malformed, has non-positive token
or pricing bounds, or declares an unsupported provider integration.

#### Scenario: A role references an unknown profile
- **WHEN** runtime configuration binds an AI role to a profile that is absent from the registry
- **THEN** the affected service does not begin model calls with an arbitrary fallback

#### Scenario: A profile contains an invalid budget bound
- **WHEN** a profile has an empty model ID or invalid token/pricing accounting input
- **THEN** configuration validation fails before an affected call is accepted

### Requirement: Profile capabilities are explicit and enforceable

The registry SHALL expose each profile's declared support for strict structured
output, tool calling, streaming text, and non-streaming text. A consumer MUST
validate the capability required by its role before invoking the profile.

#### Scenario: A tool-planning role receives a schema-only profile
- **WHEN** a role requiring tool calling resolves a profile that does not declare tool-calling support
- **THEN** the service rejects the binding before sending a provider request

#### Scenario: A strict-schema role receives a compatible profile
- **WHEN** a role requiring strict structured output resolves a profile declaring that capability
- **THEN** the provider request retains its established strict response contract

### Requirement: Profile identity is reproducible in audit metadata

For every model invocation or persisted AI configuration that records model
identity, the system SHALL record the resolved profile ID, version, and model
ID or a stable non-secret digest of those values. Later profile edits MUST NOT
rewrite historical records.

#### Scenario: An operator replaces a profile revision
- **WHEN** a future runtime configuration selects a newer revision of a profile
- **THEN** earlier audit and configuration records remain attributable to the profile identity used at their creation
