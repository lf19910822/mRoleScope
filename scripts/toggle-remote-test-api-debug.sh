#!/usr/bin/env bash
# Toggle the CVM's isolated test API DEBUG state. The root-owned remote helper
# validates the fixed operation; this wrapper intentionally accepts no image,
# runtime configuration, or SSH command input.

set -euo pipefail

readonly remote_host='root@118.89.68.77'

usage() {
  printf '%s\n' 'Usage: scripts/toggle-remote-test-api-debug.sh enable|disable' >&2
  exit 2
}

[[ "$#" -eq 1 ]] || usage
case "$1" in
  enable|disable)
    action="$1"
    ;;
  *)
    usage
    ;;
esac

exec ssh -o BatchMode=yes -o ConnectTimeout=15 "$remote_host" \
  "sudo -u mrolescope-deploy sudo -n /usr/local/sbin/mrolescope-test-api-debug '${action}'"
