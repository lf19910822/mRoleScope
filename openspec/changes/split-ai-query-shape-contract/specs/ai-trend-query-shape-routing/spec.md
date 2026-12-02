# Spec Delta

## Purpose

让趋势请求先得到一个可验证的语义路由，并且只在确认需要交叉统计时提取筛选和分组角色，使模型替换不会改变应用拥有的统计执行规则。

## ADDED Requirements

### Requirement: Trend routing is independent from cross execution policy

Every request classified with `trend` SHALL first receive one bounded route
decision of either ordinary trend or cross statistics. The route decision
MUST NOT carry statistic names, sorting policy, curve policy, limits, formal
values, identifiers, SQL, or executable parameters.

#### Scenario: A single-dimension trend takes the ordinary route
- **WHEN** a user requests one technology's job trend without a confirmed
  different filter dimension
- **THEN** the system SHALL continue ordinary trend planning without a
  cross-scope model request

#### Scenario: A scoped grouping request takes the cross route
- **WHEN** the route decision identifies a current-statistics cross request
- **THEN** the system SHALL request only its semantic filter and grouping
  roles before any cross-statistics execution

### Requirement: Cross-scope proposals contain only user-confirmable meaning

A cross-scope proposal SHALL contain only bounded include/exclude filter
roles, their literal user terms, and one grouping role for each sub-question.
Every supplied term MUST belong to the original user request and resolve
against the same formal filter snapshot before it can influence a result.

#### Scenario: A backend technology query supplies semantic scope
- **WHEN** a user asks which technologies occur in backend positions
- **THEN** the accepted scope SHALL identify the job-family filter and the
  technology grouping without requiring a model-supplied statistic or order

#### Scenario: A proposal tries to supply execution policy
- **WHEN** a cross-scope proposal includes a statistic, ordering, limit,
  internal identifier, SQL, or another unknown execution field
- **THEN** the system SHALL reject it before Serving statistics or user output

### Requirement: Application owns fixed cross-statistics fields

For an accepted cross scope, the application SHALL construct the current-job
statistic, descending ranking, requested-or-default display limit, independent
curve policy, and internal identifiers from product rules and the user's
wording. Model output MUST NOT override any of those fields.

#### Scenario: An accepted scope becomes a verified statistics plan
- **WHEN** filter and grouping roles have passed formal-snapshot validation
- **THEN** the executed statistics plan SHALL use the application-defined
  current-effective-job metric and shall not depend on a model metric value

#### Scenario: A user asks for a limited ranking
- **WHEN** the user wording explicitly requests a ranking size
- **THEN** the application SHALL derive that size from the wording rather than
  accepting a model-supplied display limit

### Requirement: One route correction and safe fallback remain bounded

When a route is ordinary or invalid despite a complete high-confidence cross
scope, the system SHALL send at most one server-authored route correction. If
the correction still cannot establish a usable cross route, the application
SHALL use its verified scope when complete and SHALL never substitute a global
ranking for a confirmed scoped request.

#### Scenario: A corrected route becomes cross
- **WHEN** the one allowed route correction returns cross
- **THEN** the system SHALL obtain and validate a cross scope before executing
  the application-owned statistics plan

#### Scenario: A cross-scope response is invalid after a cross route
- **WHEN** the semantic cross-scope response is invalid and a complete
  high-confidence application scope exists
- **THEN** the system SHALL use that verified scope without a second correction
  or an unscoped substitute

### Requirement: Model transport profiles use the same split semantics

Every approved query-shape model profile SHALL use the route contract and,
only after a cross route, the cross-scope contract. A strict-schema profile
MUST NOT receive a conditional ordinary-or-cross union schema. Both contracts
MUST omit tools and executable data.

#### Scenario: A strict-schema profile handles a cross request
- **WHEN** an approved strict-schema query-shape model handles a cross request
- **THEN** it SHALL receive a route schema followed by a cross-scope-only
  schema, neither of which exposes fixed execution fields or tools

#### Scenario: A JSON Object profile handles the same request
- **WHEN** an approved JSON Object query-shape model handles the same request
- **THEN** it SHALL be decoded and validated against the same semantic route
  and cross-scope contracts before application execution

### Requirement: Query-shape diagnostics remain bounded and non-sensitive

The aggregate audit and controlled DEBUG trace SHALL distinguish route and
cross-scope stages, their validation outcomes, any one route correction, and
the terminal route using closed safe values only. They MUST NOT persist or
expose prompt text, model response text, JD content, SQL, formal values, or
credentials.

#### Scenario: A cross-scope validation failure is diagnosable
- **WHEN** a cross-scope response fails semantic validation
- **THEN** DEBUG SHALL expose only the stage and safe failure category or field,
  while normal audit retains only its bounded route outcome
