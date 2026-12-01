#!/usr/bin/env bash
# Exercise the local DEBUG-toggle command without contacting the CVM.

set -euo pipefail

readonly repository_root="$(cd -- "$(dirname -- "$0")/.." && pwd)"
readonly source_wrapper="$repository_root/scripts/toggle-remote-test-api-debug.sh"
temporary_dir="$(mktemp -d)"

cleanup() {
  rm -rf -- "$temporary_dir"
}
trap cleanup EXIT

die() {
  printf 'test remote DEBUG-toggle wrapper failed: %s\n' "$1" >&2
  exit 1
}

[[ -f "$source_wrapper" ]] || die 'local DEBUG-toggle wrapper does not exist'
mkdir -p "$temporary_dir/bin"

cat >"$temporary_dir/bin/ssh" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$@" >"${MROLESCOPE_TEST_SSH_LOG}"
MOCK
chmod 0755 "$temporary_dir/bin/ssh"

run_wrapper() {
  PATH="$temporary_dir/bin:$PATH" "$source_wrapper" "$@"
}

export MROLESCOPE_TEST_SSH_LOG="$temporary_dir/ssh.log"
if run_wrapper unexpected >"$temporary_dir/invalid.log" 2>&1; then
  die 'wrapper accepted an invalid action'
fi
[[ ! -e "$MROLESCOPE_TEST_SSH_LOG" ]] || die 'invalid local action contacted the CVM'

run_wrapper enable
grep -Fqx 'root@118.89.68.77' "$MROLESCOPE_TEST_SSH_LOG" \
  || die 'wrapper did not target the fixed CVM host'
grep -Fqx 'sudo -u mrolescope-deploy sudo -n /usr/local/sbin/mrolescope-test-api-debug '\''enable'\''' \
  "$MROLESCOPE_TEST_SSH_LOG" \
  || die 'wrapper did not invoke the fixed enable helper through the deployment account'
grep -Fqx 'BatchMode=yes' "$MROLESCOPE_TEST_SSH_LOG" \
  || die 'wrapper did not require batch SSH authentication'
grep -Fqx 'ConnectTimeout=15' "$MROLESCOPE_TEST_SSH_LOG" \
  || die 'wrapper did not bound SSH connection time'
if grep -Eq 'sha256:|mrolescope-api@|\<(pull|build|push)\>' "$MROLESCOPE_TEST_SSH_LOG"; then
  die 'wrapper accepted or selected an image'
fi

run_wrapper disable
grep -Fqx 'sudo -u mrolescope-deploy sudo -n /usr/local/sbin/mrolescope-test-api-debug '\''disable'\''' \
  "$MROLESCOPE_TEST_SSH_LOG" \
  || die 'wrapper did not invoke the fixed disable helper through the deployment account'

printf '%s\n' 'test remote DEBUG-toggle wrapper passed'
