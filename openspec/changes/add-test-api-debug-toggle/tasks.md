# Tasks

## 1. Lock the isolated toggle protocol with tests

- [x] 1.1 Add failing hermetic helper tests for `enable` and `disable`: reuse only the recorded digest, reject invalid callers/arguments, do not pull/build/push, set or remove exact relay sources, and retain loopback-only isolation; verify the focused helper suite fails before implementation.
- [x] 1.2 Add failing rollback tests for an unhealthy or incorrectly bound recreated test API; verify the helper restores the prior DEBUG setting and same digest while preserving bounded success/failure records.

## 2. Implement the controlled CVM operation

- [x] 2.1 Implement the root-owned `mrolescope-test-api-debug` helper with fixed paths, shared lock, root/deployment-account guards, validated current digest, atomic one-field runtime update, exact-gateway injection, health/binding verification, compensating rollback, and redacted records; verify the helper tests pass.
- [x] 2.2 Add the local `scripts/toggle-remote-test-api-debug.sh enable|disable` wrapper with batch-mode SSH and no image inputs; document the command and verify invalid local arguments never contact the CVM helper.

## 3. Install and guard the deployment asset

- [x] 3.1 Extend bootstrap to download, syntax-check, install, and narrowly authorize the new helper without broadening existing sudo permissions; update deployment-boundary assertions and verify their focused tests pass.
- [x] 3.2 Update the test API deployment helper tests/mocks to prove the DEBUG toggle and normal image release share the same operation lock without reading or printing runtime secrets; verify all related shell tests pass.

## 4. Regression verification

- [x] 4.1 Run formatting, targeted shell helper tests, `make deploy-config-check`, and `git diff --check`; verify all pass.
- [x] 4.2 Run the applicable full Go/Python and deployment-asset verification suite plus `openspec validate add-test-api-debug-toggle --strict`; record any intentionally skipped database-dependent suite.

## Workflow follow-up

- After explicit test-release authorization, deploy the reviewed main revision once so bootstrap installs the helper, then use `enable` and `disable` against the test API to verify revision stability, healthy loopback binding, DEBUG availability while enabled, and 404 while disabled.
- Archive the change after review and test-environment acceptance are complete.
