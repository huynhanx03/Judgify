# Tools
DOCKER  ?= docker
COMPOSE := $(DOCKER) compose

# Local development
.PHONY: dev-bootstrap run-local run-api run-website website-install bootstrap-admin infra-up infra-down
INFRA_COMPOSE := $(COMPOSE) --file docker/infrastructure/docker-compose.yml

dev-bootstrap:
	bash api/dev-bootstrap.sh
	cd api && npm ci

run-local:
	$(COMPOSE) up --build

run-api:
	cd api && go run ./cmd/server

run-website:
	npm run dev

bootstrap-admin:
	@set -eu; \
	values="$$($(COMPOSE) config --environment | awk -F= '$$1 == "JUDGIFY_BOOTSTRAP_ADMIN_USERNAME" || $$1 == "JUDGIFY_BOOTSTRAP_ADMIN_PASSWORD" { key = $$1; sub(/^[^=]*=/, "", $$0); print key "=" $$0 }')"; \
	username="$$(printf '%s\n' "$$values" | sed -n 's/^JUDGIFY_BOOTSTRAP_ADMIN_USERNAME=//p')"; \
	password="$$(printf '%s\n' "$$values" | sed -n 's/^JUDGIFY_BOOTSTRAP_ADMIN_PASSWORD=//p')"; \
	test -n "$$username" && test -n "$$password" || { echo "Set JUDGIFY_BOOTSTRAP_ADMIN_USERNAME and JUDGIFY_BOOTSTRAP_ADMIN_PASSWORD in .env" >&2; exit 2; }; \
	printf '%s\n' "$$password" | (cd api && go run ./cmd/judgify bootstrap-admin --username "$$username" --password-stdin)

infra-up:
	$(INFRA_COMPOSE) up --detach --wait

infra-down:
	$(INFRA_COMPOSE) down

# Code generation
.PHONY: generate generate-ent mocks
generate: generate-ent mocks

generate-ent:
	cd api && go generate ./...

mocks:
	bash api/scripts/generate-mocks.sh

# Database migrations
.PHONY: migrate-diff migrate-clean migrate-apply migrate-status
DB_URL ?=

migrate-diff:
	@name="$(name)"; \
	if [ -z "$$name" ]; then name="change"; fi; \
	cd api && atlas migrate diff "$$name" --env local

migrate-clean:
	rm -f api/migration/*.sql api/migration/atlas.sum

migrate-apply:
	cd api && go run ./cmd/migrate

migrate-status:
	@test -n "$(DB_URL)" || { echo "DB_URL is required for migrate-status" >&2; exit 2; }
	cd api && atlas migrate status \
		--dir "file://migration" \
		--url "$(DB_URL)"

# Container images and topology
.PHONY: docker-build-api docker-build-worker docker-build-migrate docker-build-website docker-build-sandbox docker-build
VERSION           ?= dev
VCS_REF           ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || printf unknown)
SOURCE_DATE_EPOCH ?= $(shell git log -1 --format=%ct 2>/dev/null || printf 0)
BUILD_DATE        ?= $(shell git log -1 --format=%cI 2>/dev/null || printf 1970-01-01T00:00:00Z)

include docker/sandbox/build.mk

OCI_BUILD_ARGS = \
	--build-arg VERSION=$(VERSION) \
	--build-arg VCS_REF=$(VCS_REF) \
	--build-arg SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH) \
	--build-arg BUILD_DATE=$(BUILD_DATE)

API_BUILD_ARGS = \
	--file api/Dockerfile

docker-build-api:
	$(DOCKER) buildx build --load \
		$(API_BUILD_ARGS) \
		--target api \
		$(OCI_BUILD_ARGS) \
		--tag judgify/api:$(VERSION) .

docker-build-worker:
	$(DOCKER) buildx build --load \
		$(API_BUILD_ARGS) \
		--target worker \
		$(OCI_BUILD_ARGS) \
		--tag judgify/worker:$(VERSION) .

docker-build-migrate:
	$(DOCKER) buildx build --load \
		$(API_BUILD_ARGS) \
		--target migrate \
		$(OCI_BUILD_ARGS) \
		--tag judgify/migrate:$(VERSION) .

docker-build-website:
	$(DOCKER) buildx build --load \
		--file website/Dockerfile \
		--target runtime \
		--build-arg NEXT_PUBLIC_API_URL=/api \
		$(OCI_BUILD_ARGS) \
		--tag judgify/website:$(VERSION) .

docker-build-sandbox:
	$(DOCKER) buildx build --load \
		--file docker/sandbox/Dockerfile \
		$(SANDBOX_RUNTIME_BUILD_ARGS) \
		$(OCI_BUILD_ARGS) \
		--tag judgify/sandbox:$(VERSION) .

docker-build: docker-build-api docker-build-worker docker-build-migrate docker-build-website docker-build-sandbox

.PHONY: docker-config verify-topology verify-packaging
docker-config:
	$(COMPOSE) \
		--env-file deploy/env.production.example \
		--file deploy/compose.production.yml \
		config

verify-topology:
	scripts/verify/topology_test.sh

verify-packaging: verify-topology docker-config

# Tests
.PHONY: test-integration test-unit test-race test-frontend
test-integration:
	cd api && go run -tags=integration ./internal/testutil/integration

test-unit:
	JUDGIFY_ARCH_STRICT=1 bash scripts/verify/go.sh unit

test-race:
	JUDGIFY_ARCH_STRICT=1 bash scripts/verify/go.sh race

test-frontend:
	bash scripts/verify/frontend.sh

# Verification and release
.PHONY: verify-generated verify-architecture verify-architecture-strict verify-database-baseline verify-migrations verify-integration verify-go verify-contracts verify-supply-chain verify-backend verify verify-release release-evidence
verify-generated:
	bash scripts/verify/generated.sh

verify-architecture:
	cd api && go test ./internal/architecture -count=1

verify-architecture-strict:
	cd api && JUDGIFY_ARCH_STRICT=1 go test ./internal/architecture -count=1

verify-database-baseline:
	bash scripts/verify/database_baseline_test.sh
	scripts/verify/database_baseline.sh

verify-migrations:
	scripts/verify/migrations.sh --check

verify-integration: verify-database-baseline
	@test -n "$(JUDGIFY_BACKUP_RESTORE_DRIVER)" || { echo "JUDGIFY_BACKUP_RESTORE_DRIVER is required for destructive backup/restore integration" >&2; exit 2; }
	test/operations/backup_restore_test.sh

verify-go: verify-go-quality verify-go-security

.PHONY: verify-go-quality verify-go-security
verify-go-quality:
	bash scripts/verify/go.sh quality

verify-go-security:
	bash scripts/verify/go.sh security

verify-contracts:
	scripts/verify/contracts.sh

verify-supply-chain:
	scripts/verify/supply_chain.sh --check

verify-backend: test-integration test-unit test-race verify-go

verify: verify-backend test-frontend verify-contracts verify-supply-chain

verify-release:
	JUDGIFY_VERIFY_MODE=release $(MAKE) verify
	scripts/verify/migrations.sh --integration
	$(MAKE) verify-packaging

release-evidence:
	scripts/verify/supply_chain.sh --evidence
