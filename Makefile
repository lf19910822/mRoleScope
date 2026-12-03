.DEFAULT_GOAL := help

# The development image has legacy docker-compose; newer systems can override
# this with: make COMPOSE='docker compose' <target>
COMPOSE ?= docker-compose
# The remote CVM uses the Docker Compose v2 plugin. Compose v1 predates
# `profiles` and cannot faithfully validate the one-shot worker definition.
DEPLOY_COMPOSE ?= $(shell docker compose version >/dev/null 2>&1 && printf 'docker compose')

.PHONY: help fmt test test-go test-python collector-fixture db-up db-down migrate-up api deploy-config-check remote-release-verify

help:
	@printf '%s\n' 'Targets: fmt test collector-fixture db-up db-down migrate-up api deploy-config-check remote-release-verify'

fmt:
	gofmt -w $$(find cmd internal -name '*.go' -type f)

test: test-go test-python

test-go:
	go test ./cmd/... ./internal/...

test-python:
	python3 -m unittest collector.test_collector

collector-fixture:
	@task_tmp="$$(mktemp -d)"; \
	python3 collector/mihoyo_collector.py --run-id local-fixture --fixture collector/fixtures/complete_collection.json --output-dir "$$task_tmp/run"; \
	printf '%s\n' "fixture written to $$task_tmp/run"

db-up:
	$(COMPOSE) up -d postgres

db-down:
	$(COMPOSE) down

migrate-up:
	$(COMPOSE) run --rm migrate

api:
	go run ./cmd/api

deploy-config-check:
	bash -n deploy/remote-development/bootstrap.sh \
		deploy/remote-development/mrolescope-cert-issue \
		deploy/remote-development/mrolescope-cert-renew \
		deploy/remote-development/mrolescope-deploy \
		deploy/remote-development/mrolescope-test-api-deploy \
		deploy/remote-development/mrolescope-test-api-debug \
		deploy/remote-development/mrolescope-operations \
		deploy/remote-development/mrolescope-sync \
		deploy/remote-development/mrolescope-analysis \
		deploy/remote-development/mrolescope-backfill-versioned-content \
		deploy/remote-development/mrolescope-dictionary \
		deploy/remote-development/mrolescope-release \
		deploy/remote-development/mrolescope-ai-analysis \
		deploy/remote-development/mrolescope-ai-evaluation
	bash scripts/check-remote-development-sync-release.sh deploy/remote-development/mrolescope-sync
	bash scripts/check-remote-development-analysis-release.sh deploy/remote-development/mrolescope-analysis
	bash scripts/check-remote-development-backfill-release.sh deploy/remote-development/mrolescope-backfill-versioned-content
	bash scripts/check-bootstrap-asset-mirror-fallback.sh deploy/remote-development/bootstrap.sh
	bash scripts/test-mrolescope-cert-operations.sh
	bash scripts/check-public-preview-release.sh
	bash scripts/check-remote-development-dictionary-release.sh
	bash scripts/check-remote-development-release-lifecycle.sh
	bash scripts/test-check-remote-development-ai-analysis.sh
	bash scripts/check-remote-development-ai-analysis.sh
	bash scripts/test-check-remote-development-ai-evaluation.sh
	bash scripts/check-remote-development-ai-evaluation.sh deploy/remote-development/mrolescope-ai-evaluation deploy/remote-development/compose.yaml
	bash scripts/check-remote-development-ai-model-profiles.sh deploy/remote-development/compose.yaml deploy/remote-development/test-api.compose.yaml deploy/remote-development/ai-model-registry.example.json
	bash scripts/test-check-remote-development-compose.sh
	bash scripts/check-remote-development-compose.sh deploy/remote-development/compose.yaml
	bash scripts/check-remote-test-api-deployment.sh
	bash scripts/test-mrolescope-deploy-web-edge.sh
	bash scripts/test-mrolescope-test-api-deploy.sh
	bash scripts/test-mrolescope-test-api-debug.sh
	bash scripts/test-toggle-remote-test-api-debug.sh
	bash scripts/test-mrolescope-deploy-image-cleanup.sh
	bash scripts/test-release-remote-development.sh
	bash scripts/test-deployment-asset-fingerprint.sh
	@if [ -z "$(DEPLOY_COMPOSE)" ]; then \
		printf '%s\n' 'Docker Compose v2 plugin is unavailable; static network-boundary checks passed, and CI/CVM will run the full Compose v2 config check.'; \
	else \
		MROLESCOPE_API_IMAGE=docker.io/mrolescopeverify/mrolescope-api@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \
		MROLESCOPE_MIGRATE_IMAGE=docker.io/mrolescopeverify/mrolescope-migrate@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb \
		MROLESCOPE_WORKER_IMAGE=docker.io/mrolescopeverify/mrolescope-worker@sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc \
		MROLESCOPE_WEB_EDGE_IMAGE=docker.io/mrolescopeverify/mrolescope-web-edge@sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd \
		POSTGRES_DB=mrolescope_verify \
		POSTGRES_USER=mrolescope_verify \
		POSTGRES_PASSWORD=not-a-real-password \
		DATABASE_URL='postgres://mrolescope_verify:not-a-real-password@postgres:5432/mrolescope_verify?sslmode=disable' \
		MROLESCOPE_INVITE_BCRYPT_HASH='\$$2b\$$04\$$C6UzMDM.H6dfI/f/IKcEe.2Jp3P3XwD1d5W3hQ5QJ6GQq8H0nT0mK' \
		MROLESCOPE_SESSION_SIGNING_SECRET=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \
		MROLESCOPE_AI_MODEL_REGISTRY_JSON="$$(tr -d '\n' < deploy/remote-development/ai-model-registry.example.json)" \
		MROLESCOPE_AI_EVALUATION_PROFILE=current-v1 \
		COS_ENDPOINT=https://cos.ap-shanghai.myqcloud.com \
		COS_REGION=ap-shanghai \
		COS_BUCKET=mrolescope-1234567890 \
		COS_ACCESS_KEY_ID=not-a-real-access-key \
		COS_SECRET_ACCESS_KEY=not-a-real-secret \
		$(DEPLOY_COMPOSE) -f deploy/remote-development/compose.yaml config --quiet; \
		MROLESCOPE_TEST_API_IMAGE=docker.io/mrolescopeverify/mrolescope-api@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \
		DATABASE_URL='postgres://mrolescope_verify:not-a-real-password@postgres:5432/mrolescope_verify?sslmode=disable' \
		MROLESCOPE_AI_MODEL_REGISTRY_JSON="$$(tr -d '\n' < deploy/remote-development/ai-model-registry.example.json)" \
		$(DEPLOY_COMPOSE) -f deploy/remote-development/test-api.compose.yaml config --quiet; \
	fi

remote-release-verify:
	bash scripts/verify-remote-development-release.sh
