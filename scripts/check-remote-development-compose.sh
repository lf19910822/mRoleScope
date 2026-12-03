#!/usr/bin/env bash
# Guard the network boundary that keeps PostgreSQL and the Go API private. The
# optional Web Edge alone may publish 80/443 after the separate manual domain
# gate; the API reaches it over the ordinary `edge` bridge.

set -euo pipefail

readonly compose_file="${1:-deploy/remote-development/compose.yaml}"

die() {
  printf 'remote-development Compose check failed: %s\n' "$1" >&2
  exit 1
}

[[ -f "$compose_file" ]] || die "Compose file does not exist: $compose_file"

grep -Fqx '    networks: [backend, edge, ai-edge]' "$compose_file" \
  || die 'API must be attached to backend, edge, and the dedicated AI egress network'

[[ "$(grep -Fxc '    networks: [backend]' "$compose_file")" -eq 37 ]] \
  || die 'only PostgreSQL, internal one-shots, fixed lifecycle services, and terminal audits may use backend alone'

grep -Fqx '    profiles: [sync]' "$compose_file" \
  || die 'worker must remain an explicitly requested one-shot profile'

grep -Fqx '    profiles: [analysis]' "$compose_file" \
  || die 'analysis must remain an explicitly requested one-shot profile'

grep -Fqx '    profiles: [ai-analysis]' "$compose_file" \
  || die 'AI analysis must remain an explicitly requested one-shot profile'

grep -Fqx '    profiles: [ai-model-profile-preflight]' "$compose_file" \
  || die 'AI model-profile preflight must remain an explicitly requested one-shot profile'

[[ "$(grep -Fxc '    profiles: [ai-review]' "$compose_file")" -eq 1 ]] \
  || die 'the Plus terminal review service must remain explicitly requested'

[[ "$(grep -Fxc '    profiles: [ai-output-audit]' "$compose_file")" -eq 2 ]] \
  || die 'the Plus terminal output-audit service and safe status reader must remain explicitly requested'

[[ "$(grep -Fxc '    profiles: [ai-output-audit-diagnostic]' "$compose_file")" -eq 2 ]] \
  || die 'the two fixed output-audit diagnostic services must remain explicitly requested'

[[ "$(grep -Fxc '    profiles: [ai-trend-evaluation]' "$compose_file")" -eq 2 ]] \
  || die 'the fixed trend and Agent evaluation services must remain explicitly requested'

grep -Fqx '    profiles: [backfill]' "$compose_file" \
  || die 'backfill must remain an explicitly requested one-shot profile'

grep -Fqx '    profiles: [candidate-analysis]' "$compose_file" \
  || die 'candidate analysis must remain an explicitly requested one-shot profile'

grep -Fqx '    profiles: [candidate-analysis-v0.2]' "$compose_file" \
  || die 'v0.2 candidate analysis must remain an explicitly requested one-shot profile'

grep -Fqx '    profiles: [candidate-analysis-v0.3]' "$compose_file" \
  || die 'v0.3 candidate analysis must remain an explicitly requested one-shot profile'

grep -Fqx '    profiles: [candidate-analysis-v0.4]' "$compose_file" \
  || die 'v0.4 candidate analysis must remain an explicitly requested one-shot profile'

[[ "$(grep -Fxc '    profiles: [release-v0.2]' "$compose_file")" -eq 3 ]] \
  || die 'the fixed v0.2 release lifecycle services must remain explicitly requested'

[[ "$(grep -Fxc '    profiles: [release-v0.3]' "$compose_file")" -eq 1 ]] \
  || die 'the fixed v0.3 upgrade release service must remain explicitly requested'

[[ "$(grep -Fxc '    profiles: [release-v0.4]' "$compose_file")" -eq 1 ]] \
  || die 'the fixed v0.4 upgrade release service must remain explicitly requested'

[[ "$(grep -Fxc '    profiles: [dictionary]' "$compose_file")" -eq 15 ]] \
  || die 'the fixed dictionary lifecycle services must remain explicitly requested'

[[ "$(grep -Fxc '    networks: [backend, edge]' "$compose_file")" -eq 1 ]] \
  || die 'only the no-port worker may attach to the ordinary edge network without dedicated AI egress'

[[ "$(grep -Fxc '    ports:' "$compose_file")" -eq 1 ]] \
  || die 'only Web Edge may publish host ports'

grep -Fqx '      - "80:80"' "$compose_file" \
  || die 'Web Edge must publish HTTP only for redirects and ACME challenges'

grep -Fqx '      - "443:443"' "$compose_file" \
  || die 'Web Edge must publish the authenticated HTTPS entrypoint'

if grep -Fq '8080:8080' "$compose_file"; then
  die 'API port 8080 must never be published on a host interface'
fi

grep -Fqx '    internal: true' "$compose_file" \
  || die 'backend network must remain internal'

grep -Fqx '  edge: {}' "$compose_file" \
  || die 'edge network must be an ordinary bridge network'

grep -Fqx '  ai-edge: {}' "$compose_file" \
  || die 'AI egress network must be an ordinary bridge network'

service_block() {
  local service="$1"
  awk -v service="$service" '
    $0 == "  " service ":" { in_block = 1; next }
    in_block && /^  [A-Za-z0-9][A-Za-z0-9-]*:$/ { exit }
    in_block { print }
  ' "$compose_file"
}

check_web_edge() {
  local block volume_block
  block=$(service_block web-edge)
  [[ -n "$block" ]] || die 'Web Edge service was not found'
  grep -Fqx '    image: ${MROLESCOPE_WEB_EDGE_IMAGE:-docker.io/library/mrolescope-web-edge-disabled@sha256:0000000000000000000000000000000000000000000000000000000000000000}' <<<"$block" \
    || die 'Web Edge must use the supplied digest or a non-runnable legacy-release placeholder'
  grep -Fqx '    profiles: [web]' <<<"$block" \
    || die 'Web Edge must remain disabled until the manual web profile is enabled'
  grep -Fqx '    networks: [edge]' <<<"$block" \
    || die 'Web Edge may attach only to the ordinary edge network'
  grep -Fqx '      MROLESCOPE_WEB_HOSTNAME: ${MROLESCOPE_WEB_HOSTNAME:-}' <<<"$block" \
    || die 'Web Edge must receive its hostname only through root-owned runtime configuration'
  if grep -Eq 'MROLESCOPE_(INVITE_BCRYPT_HASH|SESSION_SIGNING_SECRET|WEB_AUTH_BCRYPT_HASH)' <<<"$block"; then
    die 'Web Edge must not receive invite or session secrets'
  fi
  grep -Fqx '    read_only: true' <<<"$block" \
    || die 'Web Edge root filesystem must remain read-only'
  grep -Fqx '      - no-new-privileges:true' <<<"$block" \
    || die 'Web Edge must prohibit privilege escalation'
  grep -Fqx '      - type: bind' <<<"$block" \
    || die 'Web Edge must mount only fixed TLS and ACME directories'
  grep -Fqx '        source: /etc/mrolescope/tls' <<<"$block" \
    || die 'Web Edge TLS directory must be fixed and root-owned on the host'
  grep -Fqx '        source: /var/lib/mrolescope/acme-challenge' <<<"$block" \
    || die 'Web Edge ACME directory must be fixed on the host'
  [[ "$(grep -Fxc '        read_only: true' <<<"$block")" -eq 2 ]] \
    || die 'Web Edge TLS and ACME mounts must both be read-only'
}

check_web_edge

api_block=$(service_block api)
[[ -n "$api_block" ]] || die 'API service was not found'
grep -Fqx '    networks: [backend, edge, ai-edge]' <<<"$api_block" \
  || die 'API must use the dedicated AI egress network for trend intent requests'
grep -Fqx '      MROLESCOPE_QWEN_WORKSPACE_ID: ${MROLESCOPE_QWEN_WORKSPACE_ID:-}' <<<"$api_block" \
  || die 'API must receive the reviewed Qwen Workspace ID through root-owned runtime configuration'
grep -Fqx '      MROLESCOPE_QWEN_API_KEY: ${MROLESCOPE_QWEN_API_KEY:-}' <<<"$api_block" \
  || die 'API must receive the reviewed Qwen key through root-owned runtime configuration'
for variable in \
  MROLESCOPE_AI_DEBUG_ENABLED \
  MROLESCOPE_AI_DEBUG_MAX_EVENTS \
  MROLESCOPE_AI_DEBUG_MAX_BYTES \
  MROLESCOPE_AI_DEBUG_TIMEOUT \
  MROLESCOPE_LANGFUSE_BASE_URL \
  MROLESCOPE_LANGFUSE_PROJECT_ID \
  MROLESCOPE_LANGFUSE_PUBLIC_KEY \
  MROLESCOPE_LANGFUSE_SECRET_KEY; do
  grep -Fqx "      ${variable}: \${${variable}:-}" <<<"$api_block" \
    || die "API must receive ${variable} through root-owned runtime configuration"
done

check_private_one_shot() {
  local service="$1" profile="$2" command="$3" block
  block=$(service_block "$service")
  [[ -n "$block" ]] || die "${service} service was not found"
  grep -Fqx "    profiles: [${profile}]" <<<"$block" \
    || die "${service} must use only the ${profile} profile"
  grep -Fqx "    command: ${command}" <<<"$block" \
    || die "${service} must use its fixed worker command"
  grep -Fqx '    networks: [backend]' <<<"$block" \
    || die "${service} must use only the internal backend network"
  if grep -Eq '^[[:space:]]+(COS_|ports:|volumes:)|^[[:space:]]+networks:.*edge' <<<"$block"; then
    die "${service} must not receive COS, edge-network, ports, or volumes"
  fi
}

check_private_one_shot analysis analysis '["analyze"]'
check_private_one_shot backfill backfill '["backfill-versioned-content"]'
check_private_one_shot candidate-analysis candidate-analysis '["analyze-candidate-v0.1"]'
check_private_one_shot candidate-analysis-v0.2 candidate-analysis-v0.2 '["analyze-candidate-v0.2"]'
check_private_one_shot candidate-analysis-v0.3 candidate-analysis-v0.3 '["analyze-candidate-v0.3"]'
check_private_one_shot analysis-release-v0.2 release-v0.2 '["release-v0.2", "publish"]'
check_private_one_shot analysis-withdraw-v0.2-quality release-v0.2 '["release-v0.2", "withdraw-quality"]'
check_private_one_shot analysis-withdraw-v0.2-security release-v0.2 '["release-v0.2", "withdraw-security"]'
check_private_one_shot analysis-release-v0.3 release-v0.3 '["release-v0.3", "publish-upgrade"]'
check_private_one_shot dictionary-seed dictionary '["dictionary-v0.1", "seed", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-approve dictionary '["dictionary-v0.1", "approve", "${MROLESCOPE_DICTIONARY_RULE_KEY:-}", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-prepare dictionary '["dictionary-v0.1", "prepare-analysis", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-v0.2-seed dictionary '["dictionary-v0.2", "seed", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-v0.2-approve dictionary '["dictionary-v0.2", "approve", "${MROLESCOPE_DICTIONARY_RULE_KEY:-}", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-v0.2-approve-reviewed dictionary '["dictionary-v0.2", "approve-reviewed", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-v0.2-prepare dictionary '["dictionary-v0.2", "prepare-analysis", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-v0.3-seed dictionary '["dictionary-v0.3", "seed", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-v0.3-approve dictionary '["dictionary-v0.3", "approve", "${MROLESCOPE_DICTIONARY_RULE_KEY:-}", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-v0.3-approve-reviewed dictionary '["dictionary-v0.3", "approve-reviewed", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot dictionary-v0.3-prepare dictionary '["dictionary-v0.3", "prepare-analysis", "${MROLESCOPE_DICTIONARY_OPERATOR:-}"]'
check_private_one_shot ai-output-audit-diagnostic-prepare ai-output-audit-diagnostic '["analyze-ai", "prepare-output-audit-diagnostic"]'
check_private_one_shot ai-model-profile-preflight ai-model-profile-preflight '["validate-ai-model-profiles"]'

check_terminal_review() {
  local service="$1" block
  block=$(service_block "$service")
  [[ -n "$block" ]] || die "${service} service was not found"
  grep -Fqx '    profiles: [ai-review]' <<<"$block" \
    || die "${service} must use only the ai-review profile"
  grep -Fqx '    command: ["review-ai"]' <<<"$block" \
    || die "${service} must use its fixed terminal-review command"
  grep -Fqx '    networks: [backend]' <<<"$block" \
    || die "${service} must use only the internal backend network"
  grep -Fqx '    stdin_open: true' <<<"$block" \
    || die "${service} must keep standard input open for its direct-terminal session"
  grep -Fqx '    tty: true' <<<"$block" \
    || die "${service} must allocate a TTY for its direct-terminal session"
  if grep -Eq '^[[:space:]]+(MROLESCOPE_QWEN_API_KEY:|COS_|ports:|volumes:)|^[[:space:]]+networks:.*edge' <<<"$block"; then
    die "${service} must not receive the provider key, COS, an external network, a host port, or raw-data volumes"
  fi
}

check_terminal_review ai-review

check_output_audit_mount() {
  local service="$1" mode="$2" block volume_block
  block=$(service_block "$service")
  [[ -n "$block" ]] || die "${service} service was not found"
  volume_block=$(awk '
    /^    volumes:$/ { in_volumes = 1; next }
    in_volumes && /^    [A-Za-z][A-Za-z0-9_-]*:/ { exit }
    in_volumes { print }
  ' <<<"$block")
  [[ -n "$volume_block" ]] || die "${service} must receive its fixed audit-directory mount"
  [[ "$(grep -Ec '^      - ' <<<"$volume_block")" -eq 1 ]] \
    || die "${service} must receive exactly one fixed audit-directory mount"
  grep -Fqx '      - type: bind' <<<"$volume_block" \
    || die "${service} audit mount must be a bind mount"
  grep -Fqx '        source: /var/lib/mrolescope/ai-output-audit' <<<"$volume_block" \
    || die "${service} must mount only the fixed audit directory"
  grep -Fqx '        target: /var/lib/mrolescope/ai-output-audit' <<<"$volume_block" \
    || die "${service} audit directory target is not fixed"
  if [[ "$mode" == 'reader' ]]; then
    grep -Fqx '        read_only: true' <<<"$volume_block" \
      || die "${service} audit directory must be read-only"
  elif grep -Fqx '        read_only: true' <<<"$volume_block"; then
    die "${service} must retain its required writable audit directory"
  fi
}

# The worker image normally runs as UID 10001. The artifact root deliberately
# stays root:root mode 0700, so every service that receives this mount must
# explicitly run as container root. Those services each have a single fixed
# command and mount; other services do not get the root-only directory.
check_output_audit_root_identity() {
  local service="$1" block
  block=$(service_block "$service")
  [[ -n "$block" ]] || die "${service} service was not found"
  grep -Fqx '    user: "0:0"' <<<"$block" \
    || die "${service} must run as container root for the root-only audit directory"
}

check_terminal_output_audit() {
  local service="$1" block
  block=$(service_block "$service")
  [[ -n "$block" ]] || die "${service} service was not found"
  grep -Fqx '    profiles: [ai-output-audit]' <<<"$block" \
    || die "${service} must use only the ai-output-audit profile"
  grep -Fqx '    command: ["audit-ai"]' <<<"$block" \
    || die "${service} must use its fixed output-audit command"
  grep -Fqx '    networks: [backend]' <<<"$block" \
    || die "${service} must use only the internal backend network"
  grep -Fqx '    stdin_open: true' <<<"$block" \
    || die "${service} must keep standard input open for its direct-terminal session"
  grep -Fqx '    tty: true' <<<"$block" \
    || die "${service} must allocate a TTY for its direct-terminal session"
  check_output_audit_mount "$service" reader
  if grep -Eq '^[[:space:]]+(MROLESCOPE_QWEN_API_KEY:|COS_|ports:)|^[[:space:]]+networks:.*edge' <<<"$block"; then
    die "${service} must not receive the provider key, COS, an external network, or a host port"
  fi
}

check_terminal_output_audit ai-contract-audit

check_output_audit_status_reader() {
  local service='ai-output-audit-status' block
  block=$(service_block "$service")
  [[ -n "$block" ]] || die "${service} service was not found"
  grep -Fqx '    profiles: [ai-output-audit]' <<<"$block" \
    || die "${service} must use only the ai-output-audit profile"
  grep -Fqx '    command: ["audit-ai", "status"]' <<<"$block" \
    || die "${service} must use its fixed safe status command"
  grep -Fqx '    networks: [backend]' <<<"$block" \
    || die "${service} must use only the internal backend network"
  check_output_audit_mount "$service" reader
  if grep -Eq '^[[:space:]]+(MROLESCOPE_QWEN_API_KEY:|COS_|ports:)|^[[:space:]]+networks:.*edge' <<<"$block"; then
    die "${service} must not receive the provider key, COS, an external network, or a host port"
  fi
}

check_output_audit_status_reader

check_output_audit_diagnostic_runner() {
  local service='ai-output-audit-diagnostic' block
  block=$(service_block "$service")
  [[ -n "$block" ]] || die "${service} service was not found"
  grep -Fqx '    profiles: [ai-output-audit-diagnostic]' <<<"$block" \
    || die "${service} must use only the ai-output-audit-diagnostic profile"
  grep -Fqx '    command: ["analyze-ai", "run-output-audit-diagnostic"]' <<<"$block" \
    || die "${service} must use its fixed five-body diagnostic command"
  grep -Fqx '    networks: [backend, ai-edge]' <<<"$block" \
    || die "${service} must use only backend and the dedicated provider egress network"
  grep -Fqx '      MROLESCOPE_QWEN_API_KEY: ${MROLESCOPE_QWEN_API_KEY:-}' <<<"$block" \
    || die "${service} must receive its key only through the root-owned env-file variable"
  check_output_audit_mount "$service" writer
  if grep -Eq '^[[:space:]]+(COS_|ports:)' <<<"$block"; then
    die "${service} must not receive COS or a host port"
  fi
}

check_output_audit_diagnostic_runner

for service in ai-trial; do
  ai_block=$(service_block "$service")
  [[ -n "$ai_block" ]] || die "${service} service was not found"
  grep -Fqx '    profiles: [ai-analysis]' <<<"$ai_block" \
    || die "${service} must use only the ai-analysis profile"
  grep -Fqx '    networks: [backend, ai-edge]' <<<"$ai_block" \
    || die "${service} must use only backend and its dedicated egress network"
  grep -Fqx '      MROLESCOPE_QWEN_API_KEY: ${MROLESCOPE_QWEN_API_KEY:-}' <<<"$ai_block" \
    || die "${service} must receive its key only through the root-owned env-file variable"
  check_output_audit_mount "$service" writer
  if grep -Eq '^[[:space:]]+(COS_|ports:)' <<<"$ai_block"; then
    die "${service} must not receive COS, a host port, raw-data volumes, or the ordinary edge network"
  fi
done
[[ "$(grep -Fxc '      MROLESCOPE_QWEN_API_KEY: ${MROLESCOPE_QWEN_API_KEY:-}' "$compose_file")" -eq 5 ]] \
  || die 'the Qwen key variable must appear only in the API, profile trial, five-body diagnostic, and two fixed evaluation callers'

for service in \
  ai-output-audit-diagnostic \
  ai-trial \
  ai-contract-audit \
  ai-output-audit-status; do
  check_output_audit_root_identity "$service"
done
[[ "$(grep -Fxc '        source: /var/lib/mrolescope/ai-output-audit' "$compose_file")" -eq 4 ]] \
  || die 'only the fixed audit readers and writers may mount the root-only audit directory'

if grep -Eiq 'flash' "$compose_file"; then
  die 'future Compose services must not expose Flash'
fi
