#!/usr/bin/env bash
#
# One-time, root-run installer for the remote-development deployment boundary.
# It intentionally downloads only reviewed infrastructure assets from a full,
# immutable Git commit. It never downloads application source, builds an
# image, starts an application service, or accepts a secret.

set -euo pipefail

readonly REPOSITORY='lf19910822/mRoleScope'
readonly COMPOSE_DESTINATION='/opt/mrolescope/remote-development.compose.yaml'
readonly TEST_API_COMPOSE_DESTINATION='/opt/mrolescope/remote-test-api.compose.yaml'
readonly HELPER_DESTINATION='/usr/local/sbin/mrolescope-deploy'
readonly TEST_API_HELPER_DESTINATION='/usr/local/sbin/mrolescope-test-api-deploy'
readonly TEST_API_DEBUG_HELPER_DESTINATION='/usr/local/sbin/mrolescope-test-api-debug'
readonly SYNC_HELPER_DESTINATION='/usr/local/sbin/mrolescope-sync'
readonly ANALYSIS_HELPER_DESTINATION='/usr/local/sbin/mrolescope-analysis'
readonly BACKFILL_HELPER_DESTINATION='/usr/local/sbin/mrolescope-backfill-versioned-content'
readonly DICTIONARY_HELPER_DESTINATION='/usr/local/sbin/mrolescope-dictionary'
readonly RELEASE_HELPER_DESTINATION='/usr/local/sbin/mrolescope-release'
readonly AI_ANALYSIS_HELPER_DESTINATION='/usr/local/sbin/mrolescope-ai-analysis'
readonly AI_EVALUATION_HELPER_DESTINATION='/usr/local/sbin/mrolescope-ai-evaluation'
readonly OPERATIONS_HELPER_DESTINATION='/usr/local/sbin/mrolescope-operations'
readonly CERT_ISSUE_HELPER_DESTINATION='/usr/local/sbin/mrolescope-cert-issue'
readonly CERT_RENEW_HELPER_DESTINATION='/usr/local/sbin/mrolescope-cert-renew'
readonly SYNC_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-sync.service'
readonly SYNC_TIMER_DESTINATION='/etc/systemd/system/mrolescope-sync.timer'
readonly ANALYSIS_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-analysis.service'
readonly CANDIDATE_ANALYSIS_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-candidate-analysis.service'
readonly CANDIDATE_V02_ANALYSIS_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-candidate-analysis-v0.2.service'
readonly CANDIDATE_V03_ANALYSIS_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-candidate-analysis-v0.3.service'
readonly CANDIDATE_V04_ANALYSIS_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-candidate-analysis-v0.4.service'
readonly BACKFILL_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-backfill-versioned-content.service'
readonly AI_TRIAL_PREPARE_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-ai-trial-prepare.service'
readonly AI_TRIAL_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-ai-trial.service'
readonly AI_EXPAND_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-ai-expand.service'
readonly AI_PUBLISH_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-ai-publish.service'
readonly CERT_RENEW_SERVICE_DESTINATION='/etc/systemd/system/mrolescope-cert-renew.service'
readonly CERT_RENEW_TIMER_DESTINATION='/etc/systemd/system/mrolescope-cert-renew.timer'
readonly DEPLOY_CONFIG_DESTINATION='/etc/mrolescope/remote-development.conf'
readonly RELEASE_DIR='/var/lib/mrolescope/releases'
readonly TEST_API_RELEASE_DIR='/var/lib/mrolescope/test-api-releases'
readonly OUTPUT_AUDIT_DIR='/var/lib/mrolescope/ai-output-audit'
readonly EVALUATION_DIR='/var/lib/mrolescope/ai-evaluation'
readonly TLS_DIR='/etc/mrolescope/tls'
readonly ACME_CHALLENGE_DIR='/var/lib/mrolescope/acme-challenge'
readonly ACME_STATE_DIR='/var/lib/mrolescope/acme'
readonly SECRETS_DIR='/etc/mrolescope/secrets'
readonly SUDOERS_DESTINATION='/etc/sudoers.d/mrolescope-deploy'
readonly ASSET_FINGERPRINT_DESTINATION='/opt/mrolescope/remote-development.assets.sha256'
readonly DEPLOY_USER='mrolescope-deploy'
readonly ASSET_MIRROR="${MROLESCOPE_ASSET_MIRROR:-github-raw}"
readonly ASSET_DOWNLOAD_ATTEMPTS=2

die() {
  printf 'mrolescope bootstrap failed: %s\n' "$1" >&2
  exit 1
}

[[ "${EUID}" -eq 0 ]] || die "run this script with sudo as root"
[[ "$#" -eq 2 || "$#" -eq 3 ]] || die "usage: $0 <full-protected-main-commit-sha> <docker-hub-namespace> [asset-fingerprint]"
readonly REF="$1"
readonly DOCKERHUB_NAMESPACE="$2"
readonly ASSET_FINGERPRINT="${3:-}"
[[ "$REF" =~ ^[a-f0-9]{40}$ ]] || die "the commit reference must be a full 40-character lowercase SHA"
[[ "$DOCKERHUB_NAMESPACE" =~ ^[a-z0-9][a-z0-9_-]{0,38}$ ]] \
  || die "the Docker Hub namespace must contain only lowercase letters, digits, hyphens, or underscores"
if [[ -n "$ASSET_FINGERPRINT" && ! "$ASSET_FINGERPRINT" =~ ^[a-f0-9]{64}$ ]]; then
  die 'the deployment asset fingerprint must be 64 lowercase hexadecimal characters'
fi

command -v curl >/dev/null 2>&1 || die "curl is required"
command -v docker >/dev/null 2>&1 || die "Docker Engine and the Compose plugin must be installed first"
docker compose version >/dev/null 2>&1 || die "the Docker Compose plugin is required"
command -v visudo >/dev/null 2>&1 || die "sudo/visudo is required"
command -v certbot >/dev/null 2>&1 || die "certbot is required; install it through the reviewed Ubuntu package path before bootstrap"

case "$ASSET_MIRROR" in
  github-raw|jsdelivr)
    ;;
  *)
    die "MROLESCOPE_ASSET_MIRROR must be github-raw or jsdelivr"
    ;;
esac

staging_dir=$(mktemp -d /tmp/mrolescope-bootstrap.XXXXXX)
cleanup() {
  rm -rf -- "$staging_dir"
}
trap cleanup EXIT

asset_url_for_mirror() {
  local mirror="$1" source_path="$2"

  case "$mirror" in
    github-raw)
      printf '%s\n' "https://raw.githubusercontent.com/${REPOSITORY}/${REF}/${source_path}"
      ;;
    jsdelivr)
      printf '%s\n' "https://cdn.jsdelivr.net/gh/${REPOSITORY}@${REF}/${source_path}"
      ;;
    *)
      die "unknown reviewed asset mirror: ${mirror}"
      ;;
  esac
}

download_asset_from_mirror() {
  local mirror="$1" source_path="$2" destination="$3" asset_url partial_destination attempt
  asset_url=$(asset_url_for_mirror "$mirror" "$source_path")
  partial_destination="${destination}.partial"

  for ((attempt = 1; attempt <= ASSET_DOWNLOAD_ATTEMPTS; attempt++)); do
    rm -f -- "$partial_destination"
    printf 'mRoleScope bootstrap: downloading %s via %s (attempt %d/%d)...\n' \
      "$source_path" "$mirror" "$attempt" "$ASSET_DOWNLOAD_ATTEMPTS"
    if curl --fail --location --proto '=https' --tlsv1.2 --silent --show-error \
      --connect-timeout 10 --max-time 60 \
      "$asset_url" \
      --output "$partial_destination" \
      && [[ -s "$partial_destination" ]]; then
      mv -- "$partial_destination" "$destination"
      return 0
    fi

    rm -f -- "$partial_destination"
    printf 'mRoleScope bootstrap: download of %s via %s failed (attempt %d/%d).\n' \
      "$source_path" "$mirror" "$attempt" "$ASSET_DOWNLOAD_ATTEMPTS" >&2
  done

  return 1
}

download_asset() {
  local source_path="$1" destination="$2" fallback_mirror

  if download_asset_from_mirror "$ASSET_MIRROR" "$source_path" "$destination"; then
    return
  fi

  case "$ASSET_MIRROR" in
    github-raw)
      fallback_mirror='jsdelivr'
      ;;
    jsdelivr)
      fallback_mirror='github-raw'
      ;;
  esac

  printf 'mRoleScope bootstrap: retrying %s via fallback mirror %s.\n' \
    "$source_path" "$fallback_mirror" >&2
  download_asset_from_mirror "$fallback_mirror" "$source_path" "$destination" \
    || die "could not download ${source_path} from either reviewed asset mirror"
}

download_asset 'deploy/remote-development/compose.yaml' "$staging_dir/compose.yaml"
download_asset 'deploy/remote-development/test-api.compose.yaml' "$staging_dir/test-api.compose.yaml"
download_asset 'deploy/remote-development/mrolescope-deploy' "$staging_dir/mrolescope-deploy"
download_asset 'deploy/remote-development/mrolescope-test-api-deploy' "$staging_dir/mrolescope-test-api-deploy"
download_asset 'deploy/remote-development/mrolescope-test-api-debug' "$staging_dir/mrolescope-test-api-debug"
download_asset 'deploy/remote-development/mrolescope-sync' "$staging_dir/mrolescope-sync"
download_asset 'deploy/remote-development/mrolescope-analysis' "$staging_dir/mrolescope-analysis"
download_asset 'deploy/remote-development/mrolescope-backfill-versioned-content' "$staging_dir/mrolescope-backfill-versioned-content"
download_asset 'deploy/remote-development/mrolescope-dictionary' "$staging_dir/mrolescope-dictionary"
download_asset 'deploy/remote-development/mrolescope-release' "$staging_dir/mrolescope-release"
download_asset 'deploy/remote-development/mrolescope-ai-analysis' "$staging_dir/mrolescope-ai-analysis"
  download_asset 'deploy/remote-development/mrolescope-ai-evaluation' "$staging_dir/mrolescope-ai-evaluation"
download_asset 'deploy/remote-development/mrolescope-operations' "$staging_dir/mrolescope-operations"
download_asset 'deploy/remote-development/mrolescope-cert-issue' "$staging_dir/mrolescope-cert-issue"
download_asset 'deploy/remote-development/mrolescope-cert-renew' "$staging_dir/mrolescope-cert-renew"
download_asset 'deploy/remote-development/mrolescope-cert-renew.service' "$staging_dir/mrolescope-cert-renew.service"
download_asset 'deploy/remote-development/mrolescope-cert-renew.timer' "$staging_dir/mrolescope-cert-renew.timer"
download_asset 'deploy/remote-development/mrolescope-sync.service' "$staging_dir/mrolescope-sync.service"
download_asset 'deploy/remote-development/mrolescope-sync.timer' "$staging_dir/mrolescope-sync.timer"
download_asset 'deploy/remote-development/mrolescope-analysis.service' "$staging_dir/mrolescope-analysis.service"
download_asset 'deploy/remote-development/mrolescope-candidate-analysis.service' "$staging_dir/mrolescope-candidate-analysis.service"
download_asset 'deploy/remote-development/mrolescope-candidate-analysis-v0.2.service' "$staging_dir/mrolescope-candidate-analysis-v0.2.service"
download_asset 'deploy/remote-development/mrolescope-candidate-analysis-v0.3.service' "$staging_dir/mrolescope-candidate-analysis-v0.3.service"
download_asset 'deploy/remote-development/mrolescope-candidate-analysis-v0.4.service' "$staging_dir/mrolescope-candidate-analysis-v0.4.service"
download_asset 'deploy/remote-development/mrolescope-backfill-versioned-content.service' "$staging_dir/mrolescope-backfill-versioned-content.service"
download_asset 'deploy/remote-development/mrolescope-ai-trial-prepare.service' "$staging_dir/mrolescope-ai-trial-prepare.service"
download_asset 'deploy/remote-development/mrolescope-ai-trial.service' "$staging_dir/mrolescope-ai-trial.service"
download_asset 'deploy/remote-development/mrolescope-ai-expand.service' "$staging_dir/mrolescope-ai-expand.service"
download_asset 'deploy/remote-development/mrolescope-ai-publish.service' "$staging_dir/mrolescope-ai-publish.service"
bash -n "$staging_dir/mrolescope-deploy"
bash -n "$staging_dir/mrolescope-test-api-deploy"
bash -n "$staging_dir/mrolescope-test-api-debug"
bash -n "$staging_dir/mrolescope-sync"
bash -n "$staging_dir/mrolescope-analysis"
bash -n "$staging_dir/mrolescope-backfill-versioned-content"
bash -n "$staging_dir/mrolescope-dictionary"
bash -n "$staging_dir/mrolescope-release"
bash -n "$staging_dir/mrolescope-ai-analysis"
bash -n "$staging_dir/mrolescope-ai-evaluation"
bash -n "$staging_dir/mrolescope-operations"
bash -n "$staging_dir/mrolescope-cert-issue"
bash -n "$staging_dir/mrolescope-cert-renew"
printf 'DOCKERHUB_NAMESPACE=%s\n' "$DOCKERHUB_NAMESPACE" >"$staging_dir/remote-development.conf"

if ! getent passwd "$DEPLOY_USER" >/dev/null; then
  useradd --system --user-group --home-dir /opt/mrolescope-runner --shell /usr/sbin/nologin "$DEPLOY_USER"
fi
getent group "$DEPLOY_USER" >/dev/null || die "the deployment user's private group is missing"
usermod --gid "$DEPLOY_USER" --groups "$DEPLOY_USER" --shell /usr/sbin/nologin "$DEPLOY_USER"
install -d -o "$DEPLOY_USER" -g "$DEPLOY_USER" -m 0750 /opt/mrolescope-runner

install -d -o root -g root -m 0755 /opt/mrolescope /etc/mrolescope /var/lib/mrolescope
install -d -o root -g root -m 0700 "$SECRETS_DIR" "$RELEASE_DIR" "$OUTPUT_AUDIT_DIR" "$TLS_DIR" "$ACME_CHALLENGE_DIR"
install -d -o root -g root -m 0700 "$TEST_API_RELEASE_DIR"
install -d -o root -g root -m 0700 "$EVALUATION_DIR"
install -d -o root -g root -m 0700 "$ACME_STATE_DIR"
if [[ -d "$ACME_CHALLENGE_DIR" ]]; then
  chmod 0755 "$ACME_CHALLENGE_DIR"
fi
install -o root -g root -m 0644 "$staging_dir/compose.yaml" "$COMPOSE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/test-api.compose.yaml" "$TEST_API_COMPOSE_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-deploy" "$HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-test-api-deploy" "$TEST_API_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-test-api-debug" "$TEST_API_DEBUG_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-sync" "$SYNC_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-analysis" "$ANALYSIS_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-backfill-versioned-content" "$BACKFILL_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-dictionary" "$DICTIONARY_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-release" "$RELEASE_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-ai-analysis" "$AI_ANALYSIS_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-ai-evaluation" "$AI_EVALUATION_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-operations" "$OPERATIONS_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-cert-issue" "$CERT_ISSUE_HELPER_DESTINATION"
install -o root -g root -m 0750 "$staging_dir/mrolescope-cert-renew" "$CERT_RENEW_HELPER_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-sync.service" "$SYNC_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-sync.timer" "$SYNC_TIMER_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-analysis.service" "$ANALYSIS_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-candidate-analysis.service" "$CANDIDATE_ANALYSIS_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-candidate-analysis-v0.2.service" "$CANDIDATE_V02_ANALYSIS_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-candidate-analysis-v0.3.service" "$CANDIDATE_V03_ANALYSIS_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-candidate-analysis-v0.4.service" "$CANDIDATE_V04_ANALYSIS_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-backfill-versioned-content.service" "$BACKFILL_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-ai-trial-prepare.service" "$AI_TRIAL_PREPARE_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-ai-trial.service" "$AI_TRIAL_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-ai-expand.service" "$AI_EXPAND_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-ai-publish.service" "$AI_PUBLISH_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-cert-renew.service" "$CERT_RENEW_SERVICE_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/mrolescope-cert-renew.timer" "$CERT_RENEW_TIMER_DESTINATION"
install -o root -g root -m 0644 "$staging_dir/remote-development.conf" "$DEPLOY_CONFIG_DESTINATION"
if [[ -n "$ASSET_FINGERPRINT" ]]; then
  printf '%s\n' "$ASSET_FINGERPRINT" >"$staging_dir/remote-development.assets.sha256"
  install -o root -g root -m 0644 "$staging_dir/remote-development.assets.sha256" "$ASSET_FINGERPRINT_DESTINATION"
fi

# Retire model-named service units. This does not touch immutable historical
# rows or output-audit artifacts; future execution is selected by the approved
# root-owned model profile registry instead.
for legacy_unit in \
  mrolescope-ai-plus-trial.service \
  mrolescope-ai-plus-expand.service \
  mrolescope-ai-plus-publish.service \
  mrolescope-ai-flash-trial.service; do
  systemctl disable --now "$legacy_unit" >/dev/null 2>&1 || true
  rm -f "/etc/systemd/system/$legacy_unit"
done

sudoers_candidate="$staging_dir/mrolescope-deploy.sudoers"
printf '%s\n' \
  '# Root-owned helpers validate all arguments before invoking Docker or systemd.' \
  'mrolescope-deploy ALL=(root) NOPASSWD: /usr/local/sbin/mrolescope-deploy *, /usr/local/sbin/mrolescope-test-api-deploy *, /usr/local/sbin/mrolescope-test-api-debug *, /usr/local/sbin/mrolescope-operations *' \
  >"$sudoers_candidate"
chmod 0440 "$sudoers_candidate"
visudo -cf "$sudoers_candidate" >/dev/null
install -o root -g root -m 0440 "$sudoers_candidate" "$SUDOERS_DESTINATION"
visudo -cf "$SUDOERS_DESTINATION" >/dev/null
systemctl daemon-reload

printf '%s\n' 'mRoleScope remote-development deployment boundary is installed.'
printf '%s\n' 'No application image was pulled and no runtime secret was created.'
printf '%s\n' 'The daily sync timer is installed; bootstrap did not change its enabled or active state.'
printf '%s\n' 'Next: ensure the root-only runtime env file is ready; the web profile remains disabled until its manual gate is complete.'
