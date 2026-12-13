# NATS JetStream Judge Queue Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Remove Forge and PostgreSQL `judge_jobs`; use JetStream for durable dispatch while PostgreSQL retains submission, specification, attempt, retry deadline, and fencing state.

**Architecture:** Go-common owns the reusable JetStream transport and outbox publisher over its existing transport-neutral consumer/outbox/inbox contracts. Judgify appends dispatch intent transactionally, consumes from durable pull consumers, claims and fences execution in PostgreSQL, and acknowledges only after durable business state is committed.

**Tech Stack:** Go 1.27.3, NATS Go client with JetStream, PostgreSQL, Ent, Atlas migrations, Testcontainers.

**Spec:** [`docs/superpowers/specs/2026-11-29-jetstream-judge-queue-design.md`](../specs/2026-11-29-jetstream-judge-queue-design.md)

## Global Constraints

- JetStream delivery is at least once; do not claim exactly once.
- Remove `judge_jobs`; keep PostgreSQL as source of submission, immutable spec, attempts, results, fencing, and outbox.
- Keep Redis for L2 cache; do not add NATS KV.
- Use Inbox only for short handlers whose DB effect and inbox receipt commit in one transaction; never hold it around sandbox execution.
- Keep job messages small and free of source code, test content, secrets, and large assets.
- Preserve user changes already present in both repositories; do not commit.

## Review Focus

1. Outbox publish succeeds but relay dies before marking published: cover stable JetStream message ID and DB claim idempotency in Tasks 2, 3, 6, and 7.
2. Judge finalization commits but JetStream ack is lost: cover replay without duplicate result/reward in Task 7.
3. Worker loses lease but continues running: cover stale token rejection for heartbeat and finalization in Task 7.
4. Cancellation/rejudge races with an already-published dispatch: cover stale generation acknowledgement in Task 7.
5. Different capability pools/lane fairness and global/per-user limits across pods: cover compatible routing and atomic DB admission in Tasks 7 and 9.

---

## Workstream A — Go-common JetStream transport and Forge removal

### Task 1: Add a reusable NATS JetStream test container

**Files:**
- Create: `pkg/testutil/containers/nats.go`
- Modify: `pkg/testutil/containers/constants.go`
- Test: `pkg/testutil/containers/nats_integration_test.go`

**Interfaces:**
- Produces `StartNATS(ctx, config)`, a suite-owned Testcontainers helper returning a connection URL and `Close(ctx)`.
- Uses the repository's existing pinned image and container-helper conventions; the helper starts one JetStream-enabled NATS container per integration suite, not per test case.

- [x] Write integration coverage proving JetStream is enabled and the returned URL accepts a publish and fetch.
- [x] Run the focused integration test and confirm it fails before the helper exists.
- [x] Implement the helper with explicit startup timeout, readiness check, and cleanup.
- [x] Re-run the focused integration test; it passed with Docker access. `go test ./pkg/testutil/containers` remains to run after the adapter lands.

### Task 2: Implement the reusable JetStream client, publisher, and durable pull consumer

**Files:**
- Create: `pkg/mq/jetstream/client.go`, `config.go`, `errors.go`, `publisher.go`, `consumer.go`
- Create: `pkg/mq/jetstream/client_test.go`, `publisher_test.go`, `consumer_test.go`, `integration_test.go`
- Modify: `go.mod`, `go.sum`

**Interfaces:**
- `NewClient(Config) (*Client, error)` owns one NATS connection and JetStream API handle; stream/consumer provisioning stays in infrastructure.
- `Client.Publish(ctx, subject, consumer.Message) (PublishAck, error)` publishes with stable `Nats-Msg-Id` and waits for `PubAck`.
- `Client.Consume(ctx, ConsumerConfig, consumer.Handler, consumer.DeadLetterHandler, ...consumer.Middleware) (*Consumer, error)` binds to an existing durable pull consumer.
- `Consumer.Shutdown(ctx) error` stops pulls, drains active handler work, and leaves unacked work available for redelivery.
- Outcomes map to broker actions: `Success` → synchronous ack; `Retry` → delayed NAK/backoff; `DeadLetter` → durably publish to parking subject, then ack original.

- [ ] Write tests for stable publish ID, explicit ack after success, delayed redelivery, parking publication failure retaining the original, bounded pull/concurrency, and shutdown with active work.
- [ ] Run focused unit tests and the shared-NATS integration test; confirm each new behavior fails before implementation.
- [x] Implement the minimum client API above using the official NATS Go JetStream API; do not create streams at runtime.
- [ ] Run `go test ./pkg/mq/jetstream` and race-test its consumer lifecycle.

### Task 3: Add JetStream outbox publishing and wire durable inbox storage support

**Files:**
- Create: `pkg/mq/outbox/jetstream/publisher.go`, `publisher_test.go`, `integration_test.go`
- Modify: `pkg/mq/outbox/README.md`, `pkg/mq/inbox/README.md`
- Reuse: `pkg/mq/inbox` middleware and `pkg/mq/inbox/ent.Mixin`

**Interfaces:**
- `outbox/jetstream.NewPublisher(client, routes)` implements `outbox.Publisher` with a closed destination-to-subject allowlist.
- `Publish` carries event ID, correlation ID, traceparent, tenant ID, and bounded attributes as NATS headers; payload remains byte-for-byte immutable.
- The Ent mixin is the shared schema contract; a service implements `inbox.Store` on its own transaction boundary.

- [ ] Test route rejection, metadata round-trip, PubAck reference, and duplicate publish using a stable outbox ID.
- [ ] Test that the generic Inbox contract documents and preserves commit-before-ack semantics, including duplicate receipt behavior.
- [x] Implement the publisher and documentation.
- [ ] Run `go test ./pkg/mq/outbox/... ./pkg/mq/inbox/...` plus JetStream integration tests.

### Task 4: Remove Forge from go-common

**Files:**
- Delete: `pkg/mq/forge/**`
- Delete: `pkg/mq/outbox/forge/**`
- Modify: architecture checks, `Makefile`, MQ documentation, and tests that import Forge

**Interfaces:**
- All reusable queue paths use the transport-neutral consumer/outbox contracts and JetStream adapter.
- Kafka remains an adapter; no Forge compatibility wrapper remains.

- [x] Locate every Forge import, exception, command, and documentation reference before deleting the package.
- [x] Replace supported runtime uses with the matching JetStream path; remove Forge-only tests and benchmarks instead of translating implementation-detail coverage.
- [x] Delete Forge packages and update architecture rules/docs.
- [ ] Run `go test ./pkg/mq/...`, `go test ./...`, quality checks, and all MQ integration tests.

## Workstream B — Judgify adoption and `judge_jobs` removal

### Task 5: Add Judgify NATS configuration, lifecycle wiring, and local infrastructure

**Files:**
- Modify: `api/internal/infrastructure/configuration/config.go`
- Modify: `api/config/local.yaml`, `api/config/dev.yaml`, environment binding and config tests
- Modify: `docker/infrastructure/docker-compose.yml` and relevant health/readiness wiring
- Modify: `api/internal/infrastructure/worker/runtime.go`, `production_runtime.go`, and composition wiring

**Interfaces:**
- Replace the `forge` configuration with one DI-owned NATS client configuration.
- API/worker processes share the configured stream/consumer names but only connect with least-privilege runtime credentials.
- Local Compose starts one JetStream-enabled NATS server with persistent volume; production provisioning remains declarative and separate.

- [ ] Add a config test proving NATS endpoint, TLS/auth, stream names, consumer names, pull bounds, ack wait, and shutdown timeout load from YAML/env.
- [ ] Add a local infrastructure health test/check for the NATS JetStream endpoint.
- [x] Wire one lifecycle-owned client; remove any per-feature connection creation.
- [ ] Run focused configuration and lifecycle tests.

### Task 6: Persist dispatch identity/policy and append dispatch outbox intent

**Files:**
- Modify: `api/internal/ent/schema/judge_spec.go`, `judge_attempt.go`, generated Ent code
- Modify: `api/internal/submission/adapters/driven/db/intake_writer.go`, `operations.go`
- Modify: submission event contracts and their tests
- Create: Atlas migration adding dispatch identity/policy and attempt lease/retry fields; update `atlas.sum`

**Interfaces:**
- `judge_specs` carries the stable `job_id`/dispatch identity, lane, capability routing key, priority, and maximum business attempts.
- `judge_attempts` carries the active lease expiry and retry deadline; a partial unique index permits one active attempt per dispatch.
- Intake and rejudge append `judge.dispatch_requested.v1` in the same transaction as submission/spec changes; existing `submission.queued.v1` remains a domain event and is not consumed as the judge command.

- [ ] Write top-level intake/rejudge tests asserting dispatch outbox and submission/spec commit or roll back together.
- [ ] Add migration/schema tests for the new dispatch/attempt constraints and data backfill from `judge_jobs`.
- [x] Generate Ent code and implement transaction-bound dispatch event creation.
- [ ] Run focused submission DB tests and Atlas schema/migration checks.

### Task 7: Consume judge dispatches and move leases/retries/fencing onto attempts

**Files:**
- Modify: `api/internal/judge/durable_worker.go`, execution orchestration, and worker composition
- Modify: `api/internal/submission/domain/job.go`, `api/internal/submission/usecase/job.go`, ports, DB repository, finalization/cancellation helpers
- Delete or replace: PostgreSQL job claim/reap scheduling code that exists only for `judge_jobs`
- Test: submission usecase and judge worker tests, including shared NATS + PostgreSQL integration scenarios

**Interfaces:**
- Worker pulls only when local sandbox capacity exists from the durable consumer compatible with the job's approved capability profile/lane.
- A PostgreSQL claim transaction locks the submission, enforces global/per-user limits, creates the next attempt, and issues a fresh lease token/hash.
- Heartbeat renews the DB lease and calls JetStream `InProgress`; stale workers cannot transition/finalize.
- `retry_at` in the latest failed attempt is authoritative; JetStream delayed NAK wakes the worker but does not define the retry budget.
- Finalization commits DB and outbox before synchronous ack; a duplicate sees terminal/current generation state and is acked without repeating side effects.

- [ ] Add top-level failing tests for duplicate dispatch, stale lease, retry deadline, cancellation/rejudge race, terminal redelivery, and capability/concurrency admission.
- [ ] Run the focused tests to verify the failures are caused by missing JetStream behavior.
- [x] Implement pull/claim/heartbeat/phase/retry/finalization settlement in that order; preserve DB transaction boundaries.
- [ ] Run `go test ./api/internal/submission/... ./api/internal/judge/...` and the shared PostgreSQL/NATS integration suite.

### Task 8: Move reward delivery to NATS and apply Inbox at short DB consumer boundaries

**Files:**
- Modify: `api/internal/infrastructure/worker/reward_delivery.go`, runtime/readiness/observability and config tests
- Modify: Ent schema for the service Inbox table and generated Ent code if needed
- Create: Judgify `inbox.Store` implementation bound to the existing Ent transaction/unit of work
- Modify: reward consumer route/tests

**Interfaces:**
- Reward outbox publication uses `outbox/jetstream`; reward consumption uses the shared JetStream consumer.
- Inbox receipt and reward projection changes commit in one PostgreSQL transaction; ack follows commit.
- Long judge execution does not use Inbox; its idempotency remains attempt/submission based.

- [ ] Add an integration test where the reward handler commits but the ack is lost; redelivery must not apply the reward twice.
- [ ] Add tests where handler failure rolls back both Inbox receipt and projection so redelivery can retry.
- [x] Implement service-owned Inbox storage and switch reward delivery to NATS.
- [ ] Run reward delivery and inbox integration tests.

### Task 9: Replace queue overview/realtime dependencies and remove Forge wiring

**Files:**
- Modify: `api/internal/judge/operations/query.go` and queue snapshot contract/tests
- Modify: `api/internal/infrastructure/worker/reward_delivery.go`, runtime metrics and architecture-role tests
- Modify: `api/internal/infrastructure/configuration/config.go`, YAML, env examples, and health checks
- Remove: Forge imports/config/metrics/architecture exceptions and `judge_jobs` references outside migration history

**Interfaces:**
- The operations API reports PostgreSQL active/retry/terminal attempt state. JetStream pending/in-flight/redelivery are exported as bounded metrics and shown beside DB state in Grafana; the API does not connect to NATS only to read broker statistics.
- WebSocket/SSE reads committed aggregate versions; it never consumes the judge command stream directly.
- No application code or runtime query references `judge_jobs` after the forward migration.

- [ ] Verify Grafana presents JetStream backlog metrics beside PostgreSQL attempt state, including transient disagreement between those sources.
- [ ] Test realtime duplicate/out-of-order event delivery using aggregate version.
- [x] Remove Forge metrics and config and use NATS metrics with bounded labels.
- [x] Run architecture checks and `rg` assertions ensuring no live source references remain.

### Task 10: Cut over schema, prove recovery, and verify the full system

**Files:**
- Modify: final Atlas migration, `atlas.sum`, migration inventory tests, compose and operator/run instructions
- Modify: integration test runner to start one shared PostgreSQL and one shared NATS container per suite
- Modify: Judgify and go-common CI targets only where needed for the new integration tests

**Interfaces:**
- Migration preflight refuses to drop `judge_jobs` if a live lease exists, required dispatch identity is missing, or a nonterminal job lacks an outbox dispatch intent.
- Historical terminal state remains represented by submissions and attempts; pending work is backfilled and published before worker cutover.
- Production uses a three-node JetStream cluster; local dev/test uses one persistent JetStream-enabled server.

- [ ] Add failure-injection coverage for NATS outage/quorum loss, outbox replay, worker crash after claim, ack loss after finalization, and parking/redrive.
- [ ] Exercise migration preflight with valid queued, active leased, missing mapping, and successful cutover states.
- [ ] Run all Judgify unit, race, integration, architecture, and quality targets; run go-common MQ unit/integration/quality targets.
- [ ] Verify the migration produces a schema with no `judge_jobs` table and all active dispatch identities/attempt fences intact.

## Completion checklist

- [ ] No Forge production code, test package, config, docs, image, or architecture allowlist remains.
- [x] `judge_jobs` is absent from the target schema and all active runtime code.
- [ ] All old nonterminal jobs have a durable JetStream dispatch path before the drop migration completes.
- [ ] NATS, PostgreSQL, outbox, inbox, attempt fence, retry, cancellation, rejudge, SSE/WS, and reward delivery behavior pass the integration scenarios above.
- [x] No commit or push is created.
