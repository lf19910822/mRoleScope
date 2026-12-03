#!/usr/bin/env bash
# Verify only the non-secret model-profile configuration surface. This check
# deliberately does not read a runtime env file, provider credential, or URL.
set -euo pipefail

readonly compose_file="${1:-deploy/remote-development/compose.yaml}"
readonly test_compose_file="${2:-deploy/remote-development/test-api.compose.yaml}"
readonly example_file="${3:-deploy/remote-development/ai-model-registry.example.json}"

die() {
  printf 'remote-development AI model-profile check failed: %s\n' "$1" >&2
  exit 1
}

for path in "$compose_file" "$test_compose_file" "$example_file"; do
  [[ -f "$path" ]] || die "required file does not exist: ${path}"
done

go run ./cmd/ai-model-profile-preflight -file "$example_file" >/dev/null
if MROLESCOPE_AI_MODEL_REGISTRY_JSON='{}' go run ./cmd/ai-model-profile-preflight >/dev/null 2>&1; then
  die 'invalid profile document was accepted'
fi

service_block() {
  local service="$1"
  awk -v service="$service" '
    $0 == "  " service ":" { in_block = 1; next }
    in_block && /^  [A-Za-z0-9][A-Za-z0-9-]*:$/ { exit }
    in_block { print }
  ' "$compose_file"
}

for service in \
  api \
  ai-model-profile-preflight \
  ai-trial-prepare \
  ai-output-audit-diagnostic-prepare \
  ai-output-audit-diagnostic \
  ai-trial \
  ai-expand \
  ai-publish \
  ai-status \
  ai-review \
  ai-contract-audit \
  ai-output-audit-status \
  ai-trend-evaluation \
  ai-agent-evaluation; do
  block=$(service_block "$service")
  [[ -n "$block" ]] || die "${service} service is missing"
  grep -Fqx '      MROLESCOPE_AI_MODEL_REGISTRY_JSON: ${MROLESCOPE_AI_MODEL_REGISTRY_JSON:-}' <<<"$block" \
    || die "${service} must receive the root-owned model registry"
done

for service in ai-trend-evaluation ai-agent-evaluation; do
  block=$(service_block "$service")
  grep -Fqx '      MROLESCOPE_AI_EVALUATION_PROFILE: ${MROLESCOPE_AI_EVALUATION_PROFILE:-}' <<<"$block" \
    || die "${service} must receive the root-owned evaluation profile"
  grep -Fqx '      - "-profile"' <<<"$block" \
    || die "${service} must pass an explicit evaluation profile"
done

test_block=$(awk '
  $0 == "  api-test:" { in_block = 1; next }
  in_block && /^  [A-Za-z0-9][A-Za-z0-9-]*:$/ { exit }
  in_block { print }
' "$test_compose_file")
grep -Fqx '      MROLESCOPE_AI_MODEL_REGISTRY_JSON: ${MROLESCOPE_AI_MODEL_REGISTRY_JSON:-}' <<<"$test_block" \
  || die 'test API must receive the root-owned model registry'

printf '%s\n' 'remote-development AI model-profile check passed'
