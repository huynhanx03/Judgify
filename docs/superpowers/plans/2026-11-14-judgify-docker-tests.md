# Judgify Docker and Test Cleanup Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Reuse go-common Testcontainers support so Judgify integration tests share one PostgreSQL container per run, while simplifying Docker, Make, and CI test flows.

**Architecture:** go-common owns a reusable PostgreSQL container lifecycle and keeps its existing per-test helper as a wrapper. Judgify's integration runner starts that container once, migrates once, and runs tagged tests sequentially. Local Compose continues to run the normal development stack and reuses go-common's PostgreSQL fragment.

**Tech Stack:** Go 1.27, Testcontainers for Go, PostgreSQL, Docker Compose, Make, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-11-14-docker-test-cleanup-design.md`

## Global Constraints

- Do not change production database versions, secrets, migrations, or application behavior.
- A regular local Compose database remains available for `make run-local`; Testcontainers is only for integration tests.
- One `make test-integration` invocation starts one PostgreSQL container, applies migrations once, runs tagged tests, and cleans up.
- Do not run go-common's whole test suite from Judgify and do not commit these changes.

## Review Focus

- Container startup or migration failure must still terminate the container — runner integration test and failure-path cleanup review.
- CI's digest-pinned PostgreSQL image must be the image the runner starts — runner command in the integration workflow.
- Shared database fixtures must not race between Go package processes — integration runner uses `-p=1` and runs the suite.
- Local Compose overrides must retain Judgify credentials and mounted data volume — compose config validation.
- Coverage must be reported from one unit-test invocation — unit verification script test and command output.

---

### Task 1: Add suite-level PostgreSQL lifecycle to go-common

**Files:**
- Create: `../go-common/pkg/testutil/postgres/postgres.go`
- Create: `../go-common/pkg/testutil/postgres/docker.go`
- Modify: `../go-common/pkg/testutil/containers/postgres.go`
- Modify: `../go-common/pkg/testutil/containers/constants.go`
- Modify: `../go-common/pkg/testutil/ent/postgres.go`
- Test: `../go-common/pkg/testutil/postgres/postgres_suite_integration_test.go`

**Interfaces:**
- Produce `PostgresConfig`, `DefaultPostgresConfig()`, `PostgresContainer`, and `StartPostgresContainer(ctx, config)` with `ConnectionString()` and `Close(ctx)` in `pkg/testutil/postgres`.
- Keep the existing `containers.StartPostgres(t testing.TB) string` API as a compatibility wrapper.

- [x] Add an integration test that starts a configured database, connects to it, and verifies `current_database()`.
- [x] Run the test before implementation and confirm the new API is missing.
- [x] Implement the lifecycle in `pkg/testutil/postgres` and route `StartPostgres(t)` through it without changing the existing test-facing behavior.
- [x] Run the suite-helper integration test against PostgreSQL.

### Task 2: Replace Judgify integration Compose with one-container runner

**Files:**
- Create: `api/internal/testutil/integration/main.go`
- Modify: `Makefile`
- Delete: `test/integration/run.sh`
- Delete: `test/compose.integration.yml`

**Interfaces:**
- Runner uses `containers.StartPostgresContainer` from go-common and accepts `JUDGIFY_VERIFY_POSTGRES_IMAGE` when CI pins the image.
- `make test-integration` invokes the runner from `api` with the `integration` build tag.

- [x] Add the runner entrypoint that starts one PostgreSQL, applies migrations once, and runs the tagged PostgreSQL tests with the shared DSN, without rerunning unit tests.
- [x] Keep migration and test subprocess output visible and ensure container cleanup runs on success and test failure.
- [x] Run `make test-integration` and confirm it uses one container and one migration pass. The current Judgify PostgreSQL tests fail on existing fixture assumptions: missing tenant scope and a duplicate seeded difficulty level.

### Task 3: Reuse shared infrastructure fragments in local Compose

**Files:**
- Modify: `docker-compose.yml`
- Modify: `docker/infrastructure/postgres.local.yml`
- Create: `docker/infrastructure/envoy.local.yml`
- Test: `scripts/verify/topology_test.sh` and Compose config validation.

- [x] Make Judgify's local PostgreSQL fragment extend `../go-common/docker/postgres.yml`, preserving Judgify's credentials, port, health check behavior, and volume.
- [x] Move the local Envoy service definition from the root Compose file into its own fragment; retain Judgify-specific routes in `envoy.local.yaml`.
- [x] Run `docker compose config` using local defaults.

### Task 4: Simplify test targets, coverage, and CI ordering

**Files:**
- Modify: `Makefile`
- Modify: `scripts/verify/go.sh`
- Modify: `.github/workflows/ci.yml`
- Modify: `scripts/verify/workflows_test.sh`

- [x] Make `test-unit` produce and print authored Go coverage from that one run, enforcing the configured floor in release mode.
- [x] Keep `test-race`, `test-integration`, and the single frontend target distinct; remove obsolete integration keep/down targets and unused Make aliases.
- [x] Run test tracks independently, publish the overview after test outcomes, and run quality/security after the test overview while preserving the required gate.
- [ ] Run targeted workflow checks, Make command checks, unit tests, and the full CI-relevant verification that is feasible locally.

