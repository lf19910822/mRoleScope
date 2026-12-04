# Spec Delta

## Purpose

Ensure ordinary multi-value trend questions cannot be transformed into current
cross statistics merely because the formal snapshot recognizes several values
of the same dimension.

## ADDED Requirements

### Requirement: Application fallback requires a confirmed cross-dimensional scope

The system SHALL use application-owned cross-statistics fallback only when one
statistics clause has a confirmed grouping dimension and at least one positive
filter dimension different from that grouping dimension. The fallback scope
MUST be complete, non-ambiguous, and formally grounded from the user's wording
and the request snapshot.

#### Scenario: Confirmed job-family filter and technology grouping

- **WHEN** a classified trend request asks which technologies are used by
  backend jobs and a valid application scope can be constructed
- **THEN** the system MAY issue one route correction and use the verified
  application cross-statistics fallback if that correction does not yield an
  accepted semantic scope

#### Scenario: Same-dimension technology comparison

- **WHEN** a classified trend request compares Go and Python job trends
- **THEN** the system MUST NOT create an application cross-statistics fallback
  or request a cross-scope proposal solely because both technology values are
  formally recognized

#### Scenario: Same-dimension project comparison

- **WHEN** a classified trend request compares two recognized projects
- **THEN** the system MUST retain the ordinary trend path and MUST NOT turn the
  project values into filters for a cross-statistics fallback

#### Scenario: Same-dimension location comparison

- **WHEN** a classified trend request compares Shanghai and Beijing job trends
- **THEN** the system MUST retain the ordinary trend path and MUST NOT invent a
  grouping dimension or cross-statistics scope

#### Scenario: Invalid AI cross scope for a proven ordinary comparison

- **WHEN** a request compares recognized locations and the route model selects
  `cross` but its scope proposal is invalid
- **THEN** the system MUST discard that invalid cross proposal and continue the
  ordinary trend path without executing cross statistics

### Requirement: Fallback diagnostic outcome reflects eligible evidence only

The system SHALL record an application-fallback route outcome only after it has
confirmed an eligible cross-dimensional scope. A same-dimension ordinary
request MUST remain observable as an ordinary route without a synthetic failed
correction outcome.

#### Scenario: Ordinary multi-value request has no group role

- **WHEN** a request contains multiple recognized values of one dimension but
  no user-confirmed grouping role
- **THEN** the terminal query-shape diagnostic outcome MUST be `ordinary` with
  correction status `not_needed`
