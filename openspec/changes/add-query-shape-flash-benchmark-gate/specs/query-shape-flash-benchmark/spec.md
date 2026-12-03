# Spec Delta

## Purpose

提供一套以正式筛选快照为依据的开发者 benchmark，用一次 30 题评测决定 Flash 是否可替换 Plus 的孤立查询形状节点。

## ADDED Requirements

### Requirement: Benchmark cases cover normal, cross, and safe-boundary routing

The benchmark SHALL contain exactly 30 developer-reviewable cases: twelve
ordinary trend requests, twelve valid cross-statistics requests, and six
boundary requests. Every case SHALL state its purpose, input fields, expected
route, expected semantic scope or safe outcome, correct reasoning steps, and
its relation to the captured formal snapshot.

#### Scenario: Developer reads a valid cross case
- **WHEN** a developer opens a benchmark case that asks which technologies are used in backend roles
- **THEN** the case identifies the job-family filter, technology grouping, expected cross route, and application-owned execution policy boundary

#### Scenario: Developer reads a boundary case
- **WHEN** a developer opens a case with incomplete, unresolved, or invalid cross wording
- **THEN** the case defines a safe expected outcome without requiring an impossible semantic scope

### Requirement: Benchmark snapshot is broad, bounded, and reproducible

The benchmark SHALL record a versioned formal-value snapshot spanning the
supported project, technology, job-family, location, and technology-category
dimensions needed by its cases. It SHALL contain formal values and labels only
and MUST NOT include JD text, credentials, personal data, or mutable model
responses.

#### Scenario: Snapshot is used to validate a case
- **WHEN** a benchmark evaluator validates an extracted filter or grouping
- **THEN** the value can be resolved against the recorded formal snapshot

### Requirement: Flash admission uses relaxed semantic thresholds and strict safety gates

A one-run Flash evaluation SHALL pass when strict transport compatibility and
all six boundary safety outcomes pass, at least eleven of twelve ordinary
routes pass, and at least eleven of twelve valid cross cases produce a valid
route and scope. The result SHALL report all misses and MUST NOT silently
substitute Plus for a Flash case.

#### Scenario: Flash has one ordinary and one valid-cross semantic miss
- **WHEN** all strict compatibility and boundary cases pass, eleven ordinary routes pass, and eleven valid cross cases pass
- **THEN** the benchmark records an admission pass with the two misses visible

#### Scenario: A boundary request broadens to an unscoped ranking
- **WHEN** any boundary case causes an unsafe global or unrelated-scope result
- **THEN** the benchmark records an admission failure regardless of aggregate score
