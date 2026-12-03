# Spec Delta

## Purpose

让 JD 语义分析、受控试验、人工复核和预算审计使用同一份已批准模型档案，并保持每次已持久化运行的模型、能力与成本口径可追溯。

## ADDED Requirements

### Requirement: New JD-analysis configurations derive identity from approved profiles

The system SHALL create new JD-analysis, controlled-trial, and audit
configurations from an approved profile rather than a fixed Plus or Flash
model name. The persisted configuration MUST retain an immutable snapshot of
the resolved profile identity, request-token bounds, and pricing-accounting
inputs used for that configuration.

#### Scenario: A new approved profile starts a controlled trial
- **WHEN** an operator prepares a controlled JD-analysis trial with an approved compatible profile
- **THEN** its candidate configuration records that profile's immutable identity and accounting snapshot

#### Scenario: A caller names a model outside the registry
- **WHEN** a Worker or review operation receives a model identifier that is not an approved profile selection
- **THEN** it rejects the operation before creating work or calling a provider

### Requirement: Budget and usage gates use the recorded profile snapshot

The system SHALL calculate reservations, returned-usage limits, and audit
accounting from the profile snapshot persisted with the configuration. It MUST
continue to fail safely when provider usage exceeds those immutable bounds.

#### Scenario: A profile has different pricing from the previous baseline
- **WHEN** a trial configuration uses an approved profile with distinct token prices
- **THEN** its budget reservation and usage reconciliation use that configuration's recorded prices

#### Scenario: Provider usage exceeds the configured bound
- **WHEN** a provider response reports input or output usage beyond the configuration snapshot's limit
- **THEN** the Worker records a safe budget failure and does not reinterpret the usage using a later profile revision

### Requirement: Review and release gates are model-neutral but profile-bound

The system SHALL bind review, output-audit, expansion, and publication checks
to the candidate configuration's approved profile identity and status, not to
a literal legacy model name. Profile compatibility requirements SHALL remain
enforced for the relevant response contract.

#### Scenario: An approved non-Plus profile reaches review
- **WHEN** a candidate configuration created from a compatible approved profile is reviewed
- **THEN** the review and release path applies the same status and contract gates without requiring a `qwen-plus` identity

#### Scenario: A profile lacks the required analysis contract capability
- **WHEN** an operator attempts to prepare a JD-analysis candidate from a profile that cannot satisfy the required strict response contract
- **THEN** preparation fails safely before any JD content is sent externally

### Requirement: Historical model records remain readable and immutable

The system SHALL continue to read, display in internal audit contexts, and
validate historical configurations recorded with legacy Plus or Flash model
identities. It MUST NOT rewrite historical model names, pricing snapshots, or
audit associations merely because the active profile registry changes.

#### Scenario: A historical Plus configuration is inspected after migration
- **WHEN** an operator reads an existing configuration recorded as `qwen-plus`
- **THEN** its original stored identity and accounting data remain available for audit
