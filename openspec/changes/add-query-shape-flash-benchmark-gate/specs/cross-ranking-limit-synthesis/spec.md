# Spec Delta

## Purpose

让交叉统计的展示数量由用户明确表达和产品默认规则稳定推导，支持不限数量的统计范围且不把执行策略交给模型。

## ADDED Requirements

### Requirement: Application derives cross-ranking limits from user wording

After a semantic cross scope is accepted, the application SHALL derive its
ranking limit from the matched user clause. It MUST NOT use a model-supplied
limit. Explicit positive counts, explicit single-result wording, plural
wording without a count, and unrestricted wording SHALL retain distinct
semantics.

#### Scenario: User requests a numbered ranking
- **WHEN** a cross query asks for the top three values
- **THEN** the application-owned statistics plan uses a ranking limit of three

#### Scenario: User asks which one is highest
- **WHEN** a cross query explicitly asks for a single highest value
- **THEN** the application-owned statistics plan uses a ranking limit of one

#### Scenario: User omits a display count
- **WHEN** a plural cross query does not express a ranking count
- **THEN** the application uses the established bounded product default

### Requirement: Unrestricted cross rankings remain executable

The words `全部` and `所有` SHALL create an unrestricted statistics ranking
without causing internal validation failure. Existing downstream display and
curve-capacity safeguards SHALL continue to bound what is shown to users.

#### Scenario: User asks for all grouped values
- **WHEN** a validated cross query asks for all technology values in a formal filter scope
- **THEN** the system builds and executes an unrestricted statistics plan rather than rejecting the derived ranking value

### Requirement: Fixed cross execution policy remains application-owned

For accepted cross scopes, the application SHALL continue to set the current
effective-job metric, descending order, curve policy, and internal identifiers
from product rules. Model output MUST NOT override those values.

#### Scenario: Scope contains no execution fields
- **WHEN** the route and scope model contracts identify formal filters and a grouping dimension
- **THEN** the executed cross plan uses the application-owned metric and order without requiring a model execution value
