# test-api-debug-toggle Specification

## Purpose

让受控运维能够快速切换隔离测试 API 的临时 AI DEBUG 能力，同时保持现有
immutable 镜像、正式服务和私有网络边界不受影响。

## Requirements

### Requirement: Test API DEBUG state can be explicitly toggled without an image release

The system SHALL provide an explicit enable/disable operation for the loopback-only
test API DEBUG state. The operation SHALL reuse the currently verified immutable API
digest and SHALL NOT build, push, pull, or select a different application image.

#### Scenario: Enable DEBUG on an existing healthy test API

- **WHEN** an authorized operator enables test API DEBUG
- **THEN** the test API is recreated from its currently verified digest with DEBUG enabled and becomes healthy

#### Scenario: Disable DEBUG after an investigation

- **WHEN** an authorized operator disables test API DEBUG
- **THEN** the test API is recreated from its currently verified digest with DEBUG disabled and becomes healthy

### Requirement: DEBUG toggle preserves test API isolation

The operation SHALL affect only the isolated `api-test` service. It SHALL retain the
fixed loopback-only binding and SHALL NOT start, stop, rebuild, or reconfigure the
formal API, Web Edge, worker, PostgreSQL, or any public listener.

#### Scenario: Toggle completes successfully

- **WHEN** either DEBUG state transition succeeds
- **THEN** the running test API remains bound only to the configured loopback test port and formal services are untouched

### Requirement: DEBUG relay sources remain least-privileged

When DEBUG is enabled, the test API SHALL receive only the exact Docker bridge gateway
addresses needed to relay a request from its host-loopback test port. When DEBUG is
disabled, it SHALL receive no DEBUG trusted-source allowance.

#### Scenario: Enable computes allowed relay sources

- **WHEN** DEBUG is enabled for the test API
- **THEN** the running service accepts only the existing exact bridge gateway sources and no CIDR or broad container-network allowance

#### Scenario: Disable removes allowed relay sources

- **WHEN** DEBUG is disabled for the test API
- **THEN** the running service has no DEBUG trusted-source allowance

### Requirement: Failed toggle restores the last safe test state

The operation SHALL verify the recreated test API health and loopback binding. If that
verification fails, it SHALL restore the prior DEBUG state and recreate the test API
from the same verified digest; it SHALL report a bounded failure without changing
formal services.

#### Scenario: Recreated service does not become healthy

- **WHEN** a DEBUG toggle creates an unhealthy or incorrectly bound test API
- **THEN** the system restores the preceding DEBUG configuration and test API state before reporting failure

### Requirement: Toggle operations are auditable and restricted

Only the existing deployment service account through a root-owned fixed helper SHALL
perform the state transition. Each completed or failed transition SHALL record its
requested DEBUG state, current revision, bounded outcome, and timestamp without
recording runtime secret values or diagnostic request bodies.

#### Scenario: Unauthorized direct invocation

- **WHEN** an unapproved user or invalid command attempts a DEBUG toggle
- **THEN** the helper rejects the request before altering runtime configuration or containers

#### Scenario: Successful state transition

- **WHEN** a valid DEBUG toggle completes
- **THEN** an operator can inspect a bounded record showing the requested state, immutable revision, result, and timestamp
