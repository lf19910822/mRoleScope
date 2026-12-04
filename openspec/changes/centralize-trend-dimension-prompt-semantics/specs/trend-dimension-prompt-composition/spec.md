# Spec Delta

## Purpose

为趋势智能体中需要维度语义的独立模型回合提供一致、可审阅且可验证的共享上下文，避免它们因提示词漂移而对同一维度作出不同判断。

## ADDED Requirements

### Requirement: Authoritative dimension semantics

The system SHALL maintain one versioned dimension-semantics fragment defining every supported trend dimension, representative semantic examples, and the rule that examples do not establish formal values, aliases, or user conditions.

#### Scenario: A dimension definition is revised

- **WHEN** an approved definition for a supported trend dimension changes
- **THEN** every target prompt receives the revised definition from the same versioned fragment

#### Scenario: A prompt sees a representative example

- **WHEN** a target prompt receives a semantic example from the fragment
- **THEN** the prompt states that the example is not a confirmed formal value or user-supplied condition

### Requirement: Dimension-aware target prompt composition

The system SHALL include the resolved shared dimension-semantics fragment in query-routing, cross-scope, planning, and finalization system prompts, while preserving each role's distinct output and authority constraints.

#### Scenario: Query routing receives dimension semantics

- **WHEN** a classified trend request enters query routing
- **THEN** its system prompt contains the shared fragment and retains the two-field strict route contract without tool or execution instructions

#### Scenario: Cross scope receives dimension semantics

- **WHEN** query routing selects cross and the system requests semantic scope
- **THEN** its system prompt contains the shared fragment plus only its filter and grouping role rules

#### Scenario: Planning or finalization receives dimension semantics

- **WHEN** the system requests tool planning or final Agent delivery
- **THEN** its system prompt contains the shared fragment plus its existing catalog-grounding and Draft-planning rules

### Requirement: Prompt composition drift protection

The system SHALL verify that the reviewable v2 prompt library, the resolved target prompts, and the dimensions permitted by strict Schemas remain consistent.

#### Scenario: A target prompt omits or alters the fragment

- **WHEN** a resolved target prompt no longer contains the authoritative fragment exactly once
- **THEN** automated prompt-composition verification fails

#### Scenario: The prompt fragment and dimension contract disagree

- **WHEN** the dimensions represented by the fragment differ from dimensions permitted by the relevant strict Schema
- **THEN** automated verification fails before the prompt can be released
