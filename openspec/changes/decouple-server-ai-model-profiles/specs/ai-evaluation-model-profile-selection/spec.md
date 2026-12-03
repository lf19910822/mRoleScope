# Spec Delta

## Purpose

让离线与受控 AI 评测显式选择经过批准的模型档案，并在每份评测工件中准确记录实际调用的模型身份与能力口径。

## ADDED Requirements

### Requirement: Real-model evaluations select approved profiles explicitly

The system SHALL require a real-provider evaluation to name an approved model
profile through controlled operator configuration or an explicit controlled
evaluation option. Fixture evaluation SHALL remain available without a real
profile. Real evaluation MUST NOT silently default to a legacy model profile.

#### Scenario: An operator selects an approved profile
- **WHEN** a controlled real-model evaluation names an approved compatible profile
- **THEN** each real provider call uses that profile and the evaluator validates its required capabilities before execution

#### Scenario: No real profile is selected
- **WHEN** a real-provider evaluation is requested without an explicit approved profile
- **THEN** it fails before making a provider request rather than silently using Qwen Plus

### Requirement: Evaluation artifacts identify the resolved profile

The evaluator SHALL record the profile ID, profile version, provider model ID,
and relevant contract/snapshot versions in its bounded run and trace artifacts.
The recorded identity MUST describe the model actually invoked.

#### Scenario: A real evaluation completes
- **WHEN** an evaluation produces a run report using a real model profile
- **THEN** its report and traces identify the resolved profile and provider model used for that run

#### Scenario: Two profiles are evaluated against the same snapshot
- **WHEN** operators run the same benchmark with two distinct approved profiles
- **THEN** their artifacts remain distinguishable by immutable profile identity and can be compared without overwriting each other

### Requirement: Evaluation keeps model-specific failures visible

When an approved profile lacks a required capability or returns a contract
failure, the evaluator SHALL record that outcome against the selected profile.
It MUST NOT retry the case through a different profile merely to produce a
passing result.

#### Scenario: A selected profile rejects strict response schema
- **WHEN** a strict-contract evaluation call fails for the selected profile
- **THEN** the resulting trace records the failure for that profile and no fallback model call is made
