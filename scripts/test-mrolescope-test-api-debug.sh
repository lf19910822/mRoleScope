#!/usr/bin/env bash
# Exercise the isolated test-API DEBUG helper with a hermetic Docker shim. It
# never reads a real runtime configuration or contacts the CVM.

set -euo pipefail

readonly repository_root="$(cd -- "$(dirname -- "$0")/.." && pwd)"
readonly source_helper="$repository_root/deploy/remote-development/mrolescope-test-api-debug"
temporary_dir="$(mktemp -d)"
readonly namespace='mrolescopeverify'
readonly revision='0123456789abcdef0123456789abcdef01234567'
readonly api_image="docker.io/${namespace}/mrolescope-api@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

cleanup() {
  rm -rf -- "$temporary_dir"
}
trap cleanup EXIT

die() {
  printf 'test API DEBUG helper test failed: %s\n' "$1" >&2
  exit 1
}

[[ -f "$source_helper" ]] || die 'DEBUG helper does not exist'

mkdir -p "$temporary_dir/bin" "$temporary_dir/releases"
printf '%s\n' 'services: {}' >"$temporary_dir/compose.yaml"
printf '%s\n' \
  'DATABASE_URL=placeholder' \
  'MROLESCOPE_INVITE_BCRYPT_HASH=placeholder' \
  'MROLESCOPE_SESSION_SIGNING_SECRET=placeholder' \
  'MROLESCOPE_AI_DEBUG_ENABLED=false' \
  >"$temporary_dir/runtime.env"
printf 'DOCKERHUB_NAMESPACE=%s\n' "$namespace" >"$temporary_dir/deploy.conf"
printf 'api_image=%s\nrevision=%s\nverified_at=2026-12-01T00:00:00Z\n' \
  "$api_image" "$revision" >"$temporary_dir/releases/current.env"
chmod 0644 "$temporary_dir/compose.yaml" "$temporary_dir/deploy.conf"
chmod 0600 "$temporary_dir/runtime.env" "$temporary_dir/releases/current.env"
chmod 0700 "$temporary_dir/releases"

cat >"$temporary_dir/bin/docker" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail

case "$1" in
  network)
    [[ "$2" == inspect ]] || exit 1
    if [[ " $* " == *' --format '* ]]; then
      case "${!#}" in
        mrolescope-remote-development_backend) printf '%s\n' '172.19.0.1' ;;
        mrolescope-remote-development_edge) printf '%s\n' '172.20.0.1' ;;
        mrolescope-remote-development_ai-edge) printf '%s\n' '172.21.0.1' ;;
        *) exit 1 ;;
      esac
    fi
    ;;
  compose)
    printf 'compose %s\n' "$*" >>"${MROLESCOPE_TEST_DOCKER_LOG}"
    if [[ " $* " == *' up '* ]]; then
      printf 'image=%s\n' "${MROLESCOPE_TEST_API_IMAGE:-}" >>"${MROLESCOPE_TEST_DOCKER_LOG}"
      printf 'debug-trusted-sources=%s\n' "${MROLESCOPE_AI_DEBUG_TRUSTED_SOURCES:-}" >>"${MROLESCOPE_TEST_DOCKER_LOG}"
    fi
    if [[ " $* " == *' ps -q api-test '* ]]; then
      printf '%s\n' api-test-container
    fi
    ;;
  image)
    [[ "$2" == inspect ]] || exit 1
    printf '%s\n' '0123456789abcdef0123456789abcdef01234567'
    ;;
  inspect)
    if [[ "$*" == *'.NetworkSettings.Ports'* ]]; then
      printf '%s\n' "${MROLESCOPE_TEST_PORT_BINDING:-127.0.0.1:18080}"
    elif [[ "${MROLESCOPE_TEST_UNHEALTHY:-false}" == true ]]; then
      printf '%s\n' unhealthy
    else
      printf '%s\n' healthy
    fi
    ;;
  *)
    exit 1
    ;;
esac
MOCK
chmod 0755 "$temporary_dir/bin/docker"

grep -Fqx '[[ "${EUID}" -eq 0 ]] || die '\''must be invoked through sudo'\''' "$source_helper" \
  || die 'DEBUG helper no longer has the root-only guard'
grep -Fqx 'if [[ "${SUDO_USER:-}" != '\''mrolescope-deploy'\'' ]]; then' "$source_helper" \
  || die 'DEBUG helper no longer has the allowed-caller guard'

sed \
  -e "s|/opt/mrolescope/remote-test-api.compose.yaml|$temporary_dir/compose.yaml|" \
  -e "s|/etc/mrolescope/secrets/remote-development.env|$temporary_dir/runtime.env|" \
  -e "s|/etc/mrolescope/remote-development.conf|$temporary_dir/deploy.conf|" \
  -e "s|/var/lib/mrolescope/test-api-releases|$temporary_dir/releases|g" \
  -e "s|PATH='/usr/sbin:/usr/bin:/sbin:/bin'|PATH='$temporary_dir/bin:/usr/sbin:/usr/bin:/sbin:/bin'|" \
  -e 's/attempt <= 20/attempt <= 1/g' \
  -e 's/sleep 2/true/g' \
  -e 's/^\[\[ "${EUID}" -eq 0 \]\] || die '\''must be invoked through sudo'\''$/true # test-only root identity bypass/' \
  -e '/^is_root_owned_mode() {$/,/^}$/c\is_root_owned_mode() { return 0; } # test-only ownership bypass' \
  -e 's/^\[\[ "$(stat -c '\''%U:%G:%a'\'' "$RELEASE_DIR")" == '\''root:root:700'\'' \]\] || die '\''test API release directory must be root:root mode 0700'\''$/true # test-only release ownership bypass/' \
  "$source_helper" >"$temporary_dir/mrolescope-test-api-debug"
chmod 0750 "$temporary_dir/mrolescope-test-api-debug"

run_helper() {
  env SUDO_USER=mrolescope-deploy "$temporary_dir/mrolescope-test-api-debug" "$@"
}

run_helper_as_root() {
  env -u SUDO_USER "$temporary_dir/mrolescope-test-api-debug" "$@"
}

expect_rejected() {
  local name="$1"
  shift
  if "$@" >"$temporary_dir/${name}.log" 2>&1; then
    sed -n '1,160p' "$temporary_dir/${name}.log" >&2
    die "helper accepted invalid ${name} input"
  fi
}

assert_no_image_operation() {
  if grep -Eq '(^|[[:space:]])(pull|build|push)([[:space:]]|$)' "$MROLESCOPE_TEST_DOCKER_LOG"; then
    die 'DEBUG helper performed an image operation'
  fi
}

export MROLESCOPE_TEST_DOCKER_LOG="$temporary_dir/docker.log"
cp "$temporary_dir/runtime.env" "$temporary_dir/runtime.initial.env"
cp "$temporary_dir/releases/current.env" "$temporary_dir/current.initial.env"

: >"$MROLESCOPE_TEST_DOCKER_LOG"
expect_rejected invalid-command run_helper unexpected
cmp -s "$temporary_dir/runtime.initial.env" "$temporary_dir/runtime.env" \
  || die 'invalid command changed runtime configuration'
[[ ! -s "$MROLESCOPE_TEST_DOCKER_LOG" ]] || die 'invalid command contacted Docker'

: >"$MROLESCOPE_TEST_DOCKER_LOG"
expect_rejected root-caller run_helper_as_root enable
cmp -s "$temporary_dir/runtime.initial.env" "$temporary_dir/runtime.env" \
  || die 'direct root caller changed runtime configuration'
[[ ! -s "$MROLESCOPE_TEST_DOCKER_LOG" ]] || die 'direct root caller contacted Docker'

expect_rejected unapproved-caller env SUDO_USER=unexpected "$temporary_dir/mrolescope-test-api-debug" enable
cmp -s "$temporary_dir/runtime.initial.env" "$temporary_dir/runtime.env" \
  || die 'unapproved caller changed runtime configuration'
[[ ! -s "$MROLESCOPE_TEST_DOCKER_LOG" ]] || die 'unapproved caller contacted Docker'

run_helper enable >/dev/null
grep -Fqx 'MROLESCOPE_AI_DEBUG_ENABLED=true' "$temporary_dir/runtime.env" \
  || die 'enable did not set the DEBUG state'
cmp -s "$temporary_dir/current.initial.env" "$temporary_dir/releases/current.env" \
  || die 'enable changed the immutable test API release pointer'
grep -Fqx "image=${api_image}" "$MROLESCOPE_TEST_DOCKER_LOG" \
  || die 'enable did not recreate the recorded API digest'
grep -Fqx 'debug-trusted-sources=172.19.0.1,172.20.0.1,172.21.0.1' "$MROLESCOPE_TEST_DOCKER_LOG" \
  || die 'enable did not inject only exact Docker bridge gateways'
assert_no_image_operation

success_record=$(find "$temporary_dir/releases" -maxdepth 1 -type f -name 'debug-toggle-*-success-*.env' -print -quit)
[[ -n "$success_record" ]] || die 'enable did not record a bounded successful transition'
grep -Fqx 'requested_debug=true' "$success_record" \
  || die 'success record omitted requested DEBUG state'
grep -Fqx 'prior_debug=false' "$success_record" \
  || die 'success record omitted prior DEBUG state'
grep -Fqx "revision=${revision}" "$success_record" \
  || die 'success record omitted immutable revision'

: >"$MROLESCOPE_TEST_DOCKER_LOG"
run_helper disable >/dev/null
grep -Fqx 'MROLESCOPE_AI_DEBUG_ENABLED=false' "$temporary_dir/runtime.env" \
  || die 'disable did not clear the DEBUG state'
grep -Fqx "image=${api_image}" "$MROLESCOPE_TEST_DOCKER_LOG" \
  || die 'disable did not recreate the recorded API digest'
grep -Fqx 'debug-trusted-sources=' "$MROLESCOPE_TEST_DOCKER_LOG" \
  || die 'disable retained DEBUG trusted sources'
assert_no_image_operation

: >"$MROLESCOPE_TEST_DOCKER_LOG"
cp "$temporary_dir/runtime.env" "$temporary_dir/runtime.before-lock.env"
exec 9>"$temporary_dir/releases/operation.lock"
flock -n 9
if run_helper enable >"$temporary_dir/locked.log" 2>&1; then
  die 'DEBUG helper ignored the shared test API operation lock'
fi
flock -u 9
exec 9>&-
cmp -s "$temporary_dir/runtime.before-lock.env" "$temporary_dir/runtime.env" \
  || die 'locked DEBUG toggle changed runtime configuration'
[[ ! -s "$MROLESCOPE_TEST_DOCKER_LOG" ]] \
  || die 'locked DEBUG toggle contacted Docker after lock rejection'

assert_restored_after_failed_enable() {
  local name="$1"
  local failure_record

  grep -Fqx 'MROLESCOPE_AI_DEBUG_ENABLED=false' "$temporary_dir/runtime.env" \
    || die "${name} failure did not restore the prior DEBUG state"
  [[ "$(grep -Fxc "image=${api_image}" "$MROLESCOPE_TEST_DOCKER_LOG")" -eq 2 ]] \
    || die "${name} failure did not recreate the same digest for rollback"
  grep -Fqx 'debug-trusted-sources=172.19.0.1,172.20.0.1,172.21.0.1' "$MROLESCOPE_TEST_DOCKER_LOG" \
    || die "${name} failure did not first attempt the requested DEBUG state"
  grep -Fqx 'debug-trusted-sources=' "$MROLESCOPE_TEST_DOCKER_LOG" \
    || die "${name} failure did not remove DEBUG sources during rollback"
  cmp -s "$temporary_dir/current.initial.env" "$temporary_dir/releases/current.env" \
    || die "${name} failure changed the immutable test API release pointer"
  failure_record=$(find "$temporary_dir/releases" -maxdepth 1 -type f -name 'debug-toggle-*-failed-*.env' -print -quit)
  [[ -n "$failure_record" ]] || die "${name} failure did not leave an auditable failure record"
  grep -Fqx 'requested_debug=true' "$failure_record" \
    || die "${name} failure record omitted requested state"
  grep -Fqx 'prior_debug=false' "$failure_record" \
    || die "${name} failure record omitted prior state"
  grep -Fqx "revision=${revision}" "$failure_record" \
    || die "${name} failure record omitted immutable revision"
  if grep -Eq 'DATABASE_URL|INVITE_BCRYPT|SESSION_SIGNING' "$failure_record"; then
    die "${name} failure record exposed runtime configuration"
  fi
  assert_no_image_operation
}

: >"$MROLESCOPE_TEST_DOCKER_LOG"
export MROLESCOPE_TEST_UNHEALTHY=true
if run_helper enable >"$temporary_dir/unhealthy.log" 2>&1; then
  die 'unhealthy test API was accepted as a successful DEBUG transition'
fi
unset MROLESCOPE_TEST_UNHEALTHY
assert_restored_after_failed_enable unhealthy

: >"$MROLESCOPE_TEST_DOCKER_LOG"
export MROLESCOPE_TEST_PORT_BINDING='0.0.0.0:18080'
if run_helper enable >"$temporary_dir/public-binding.log" 2>&1; then
  die 'publicly bound test API was accepted as a successful DEBUG transition'
fi
unset MROLESCOPE_TEST_PORT_BINDING
assert_restored_after_failed_enable public-binding

printf '%s\n' \
  'DATABASE_URL=placeholder' \
  'MROLESCOPE_INVITE_BCRYPT_HASH=placeholder' \
  'MROLESCOPE_SESSION_SIGNING_SECRET=placeholder' \
  'MROLESCOPE_AI_DEBUG_ENABLED=unexpected' \
  >"$temporary_dir/runtime.env"
: >"$MROLESCOPE_TEST_DOCKER_LOG"
expect_rejected malformed-debug-state run_helper enable
[[ ! -s "$MROLESCOPE_TEST_DOCKER_LOG" ]] \
  || die 'malformed DEBUG state contacted Docker'

printf '%s\n' 'test API DEBUG helper test passed'
