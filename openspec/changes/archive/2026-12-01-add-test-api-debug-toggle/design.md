# Design

## Context

See [proposal.md](proposal.md) for motivation and
[test-api-debug-toggle spec](specs/test-api-debug-toggle/spec.md) for required behavior.

The existing test API deploy helper already has the required safe primitives: it reads a
root-owned runtime file, restricts itself to the isolated Compose project, derives exact
bridge gateways for DEBUG relay, checks health and the fixed loopback binding, and records
the verified immutable digest. Its deploy mode intentionally pulls an image and updates
the `current.env` release pointer, which is inappropriate for a configuration-only action.

## Goals / Non-Goals

**Goals:**

- Make `enable` and `disable` one explicit local command each, without image build, push,
  pull, migration, or full release verification.
- Keep the toggle restricted to the deployment account and one root-owned CVM helper.
- Recreate only `api-test` from the recorded current digest, then verify health and loopback
  binding before marking a transition successful.
- Restore the prior DEBUG state and test container if a transition cannot be verified.

**Non-Goals:**

- Hot-reloading DEBUG in an existing process; API configuration is intentionally startup-only.
- Changing formal runtime configuration, production containers, databases, public ports, or
  the immutable test API release record.
- Providing a browser, public HTTP, or arbitrary SSH configuration interface.

## Decisions

### Use a separate root-owned helper and a thin local wrapper

Add `/usr/local/sbin/mrolescope-test-api-debug` with exactly `enable` and `disable` as
accepted arguments. A local `scripts/toggle-remote-test-api-debug.sh` performs only an
SSH call to that helper through the existing `mrolescope-deploy` sudo boundary. Bootstrap
installs both the helper and its narrowly scoped sudoers rule.

This makes the fast path an explicit, auditable operation rather than overloading the
image-release helper. An arbitrary `docker compose` or `sed` SSH command is rejected as
an alternative because it bypasses argument validation, recovery, and the deployment
account boundary.

### Recreate from the recorded current immutable digest without image operations

The helper reads the already-validated `test-api-releases/current.env`, validates its
root-owned mode, image namespace/digest, and source revision, then confirms the digest is
already present in the CVM daemon. It exports that exact image to the existing test Compose
definition and uses `compose up -d --no-deps --force-recreate api-test`.

It never calls `compose pull`, `docker pull`, `docker build`, `docker push`, migrations, or
the formal Compose project. Reusing the release record prevents the toggle from selecting
an arbitrary tag or different digest.

### Mutate one runtime setting atomically and preserve runtime secrets

The helper determines the previous boolean state without emitting other runtime values. It
writes a same-directory, root-owned `0600` temporary copy with only
`MROLESCOPE_AI_DEBUG_ENABLED` changed, then atomically renames it into place. The helper
does not print the file or export its contents beyond the existing Compose invocation.

When enabling, it uses the same exact-gateway derivation as the test deploy helper. When
disabling, it unsets the trusted-source variable before Compose. This preserves the
least-privileged relay behavior without creating a broad network allowlist.

### Treat the transition as a small state machine with compensating rollback

The helper takes a lock shared with the test API deployment helper. It validates inputs,
records the old state, writes the requested state, recreates `api-test`, and verifies
health plus `127.0.0.1:18080`. On any failure after mutation, it restores the old setting,
recreates `api-test` with the same digest, verifies the restored state best-effort, writes a
bounded failed toggle record, and exits non-zero. Successful and failed records contain
only requested state, prior state, revision, result, phase, and timestamp.

The existing release `current.env` is not changed: a DEBUG state transition is not an image
release.

## Risks / Trade-offs

- [Runtime file replacement could fail after the container is stopped] → perform the atomic
  replacement before recreation and use compensating restoration with the known prior state.
- [A pre-existing image was manually removed] → fail before mutating configuration; require a
  normal test API release to restore the verified digest.
- [Concurrent image release and DEBUG toggle] → use the same operation lock so only one can
  alter `api-test` at a time.
- [The local wrapper is used from a stale checkout] → it contains no image or secret inputs;
  the CVM helper remains authoritative and validates every transition.

## Migration Plan

1. Add the helper, bootstrap asset handling, sudoers permission, local wrapper, checks, and
   hermetic helper tests.
2. Release the reviewed change once through the normal test API release path so bootstrap
   installs the new root-owned helper.
3. Validate `enable` and `disable` against the test API: check health, revision stability,
   loopback-only binding, DEBUG availability while enabled, and 404 while disabled.
4. Roll back by removing the helper and wrapper in a later normal release; if a transition
   itself fails, its built-in compensating rollback restores the prior runtime state.
