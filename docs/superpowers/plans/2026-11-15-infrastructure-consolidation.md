# Infrastructure Consolidation Implementation Plan

> **For agentic workers:** Execute this plan in order in the current workspace. Keep the API and worker import graphs separate.

**Goal:** Make infrastructure initialization explicit and easy to follow, with one process runner and small resource constructors.

**Architecture:** The CLI loads `configuration.Config` and passes it into infrastructure. `infrastructure.Run` owns the process logger, resource process, and lifecycle; `bootstrap` owns only process resources; `server` owns HTTP/API composition; `worker` remains an independent runtime; application dependency wiring moves to `infrastructure/composition`.

**Tech Stack:** Go, Viper, Gin, Ent, go-common lifecycle/logger/cache.

**Spec:** User request in this conversation; preserve existing role boundaries enforced by `api/internal/architecture/runtime_roles_test.go`.

## Global Constraints

- Keep models and DTOs as plain data.
- Preserve API-without-Docker and worker-without-product-HTTP import boundaries.
- Pass loaded configuration into bootstrap; bootstrap must not load files or read environment variables.
- Do not duplicate Envoy access logs in the API process.
- Keep tests behavior-focused; run verification once after the refactor, not after every edit.

## Review Focus

- API binary must not import worker/Docker packages; retain the API role architecture check.
- Worker binary must not import Gin or product HTTP adapters; retain the worker role architecture check.
- Requests must keep Envoy `X-Request-ID` and trace context in Go request context so application logs correlate.
- Shutdown must release API/worker components before process-owned cache and database resources.
- Configuration or composition failure must close any resources opened before the failure.

---

### Task 1: Make API request context responsibilities explicit

**Files:**
- Move `api/internal/infrastructure/request_logger_context.go` to `api/internal/infrastructure/server/request_context.go`.
- Move `api/internal/infrastructure/LEGACY/gateway_identity.go` and its test into `api/internal/infrastructure/server/`.
- Update `api/internal/infrastructure/server/router.go`.

**Interfaces:**
- `requestContextLogger(*logger.Logger) gin.HandlerFunc` binds the process logger to each request context.
- `GatewayIdentity(string) gin.HandlerFunc` keeps strict Envoy request-ID validation.

- [ ] Keep request logger binding for handlers; let Envoy own production access logs and use go-common access logging only for direct local traffic.
- [ ] Remove the combined `requestLoggerContext` behavior and its environment-mode-dependent completion log.

### Task 2: Split process resources and inject configuration

**Files:**
- Refactor `api/internal/infrastructure/bootstrap/process.go`.
- Create `api/internal/infrastructure/bootstrap/database.go`, `cache.go`, `keys.go`, and `migration.go`.
- Remove `api/internal/infrastructure/bootstrap/config.go`.
- Update callers in `api/cmd/server`, `api/cmd/judge-worker`, and `api/cmd/judgify`.

**Interfaces:**
- `bootstrap.New(configuration.Config, *logger.Logger) (*bootstrap.Process, error)` receives already-loaded config and logger.
- `Process.OpenDatabase`, `Process.OpenCache`, `Process.LoadKeys`, and `Process.Migrate` retain their behavior in responsibility-specific files.

- [ ] Keep `Process` responsible for resource ownership, idempotent acquisition, composition cleanup, and close order only.
- [ ] Remove `PrepareForRole` and hidden configuration loading from bootstrap.

### Task 3: Put application wiring under infrastructure composition

**Files:**
- Move `api/internal/di/*.go` to `api/internal/infrastructure/composition/`.
- Update imports in infrastructure API and event-delivery composition.
- Update the architecture assertion that currently requires top-level `internal/di`.

**Interfaces:**
- Preserve `composition.SetupDependencies(ctx, composition.Dependencies) (*composition.Container, error)`.

- [ ] Keep domain-local composition such as `internal/realtime/di` in its domain.

### Task 4: Complete the API server package and remove the legacy staging area

**Files:**
- Set files under `api/internal/infrastructure/server/` to package `server`.
- Move `LEGACY/health.go` and `LEGACY/cron.go` plus their tests into `server/` as `health.go` and `scheduler.go`.
- Update `api/internal/infrastructure/server/api.go` and `router.go`.
- Remove `api/internal/infrastructure/LEGACY/` after all active code is relocated.

**Interfaces:**
- Preserve `server.BuildAPI(ctx, process)` as the API lifecycle-component builder.
- Preserve `server.NewHTTPServer(...)` as the stopped HTTP server constructor.

- [ ] Keep route registration and API-only composition in `server`.
- [ ] Keep Envoy authorization adapter under `authz` and event delivery under `eventdelivery`.

### Task 5: Centralize process startup in infrastructure.Run

**Files:**
- Refactor `api/internal/infrastructure/run.go` and `logger.go`.
- Update `api/cmd/server/main.go`, `api/cmd/judge-worker/main.go`, and `api/cmd/migrate/main.go`.
- Update one-shot operator commands to load configuration explicitly and construct bootstrap with it.

**Interfaces:**
- `infrastructure.Run(ctx, role, config, builder)` creates the logger/process and runs the selected lifecycle builder.
- API and worker commands pass their own builders, so the root runner does not import either role package.

- [ ] Keep OS signal handling in `cmd/*/main.go`.
- [ ] Keep migration finite and free of API, worker, Ent application, and cache graphs.

### Task 6: Remove empty/stale infrastructure files and verify once

**Files:**
- Remove empty `api/internal/infrastructure/configuration/run.go`.
- Update infrastructure documentation and architecture checks to the resulting package map.

- [ ] Run `gofmt` on changed Go files.
- [ ] Run focused infrastructure and architecture checks once after all changes; do not repeat tests between edits.
