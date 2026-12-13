# Schema, Runtime, and Replay Cleanup Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use `superpowers:executing-plans` to implement this plan task-by-task.

**Goal:** Implement the approved cleanup for Material view counts, Temporal ownership of durable business workflows, realtime event replay, content-render identity, and judge capability evidence.

**Architecture:** PostgreSQL/Ent remains the source of truth. Temporal owns durable business timers and retries; NATS/outbox and high-frequency worker control remain transport/runtime mechanisms. Realtime uses a bounded immutable event log with sequence cursors. Domain content owns authored bytes; the shared render registry owns identity/checksum and artifacts own sanitized output. Judge activation remains an audited reference to immutable probe evidence.

**Tech Stack:** Go, Ent, PostgreSQL, Atlas migrations, Temporal, NATS JetStream, existing service tests.

**Spec:** [Schema, Runtime, and Replay Cleanup](../specs/2026-12-06-schema-runtime-replay-cleanup.md)

## Global constraints

- The working tree already contains unrelated user changes. Inspect every target diff before editing and preserve it.
- Do not reset, stash, stage, commit, or rewrite committed migrations.
- Rating contest remains deferred.
- Models remain plain data. Tests must exercise behavior top-down and only add lower-layer tests for hard-to-reach invariants.
- Regenerate Ent only after schema changes are complete; do not hand-edit generated code.
- If an existing implementation already satisfies a task, verify it and record evidence instead of duplicating it.

## Phase 1 — Material view count

### Task 1: Replace daily receipts with one atomic aggregate update

**Files:** `api/internal/material/usecase/view.go`, `api/internal/material/domain/view.go`, `api/internal/ports/material.go`, `api/internal/material/adapters/driven/db/production.go`, `api/internal/ent/schema/material.go`, `api/internal/ent/schema/material_view_daily.go`, material composition and tests.

- [ ] Add/adjust a top-level view-usecase test for visible-count success, invisible/not-found behavior, and repository failure.
- [x] Replace HMAC viewer/day dedupe, receipt event, and projection interface with a direct repository operation that increments `material_stats.view_count` atomically only for published/visible Material.
- [x] Remove `MaterialViewDaily`, its Material edge, receipt/projection/reconcile code, and view outbox routing no longer used by this domain.
- [x] Remove the entity from inventory and regenerate Ent.
- [x] Update only the unshipped schema-closeout migration to drop/create the target shape; preserve tracked migrations.
- [ ] Run focused Material tests and schema/migration validation.

## Phase 2 — Realtime replay

### Task 2: Use one event table and commit-safe cursor allocation

**Files:** `api/internal/realtime/adapters/driven/db/replay.go`, `api/internal/ent/schema/realtime_event.go`, `api/internal/ent/schema/realtime_cursor_state.go`, replay/reconnect handlers and tests, migration.

- [ ] Add an integration scenario with two concurrent publishers proving a later committed cursor cannot hide an earlier event from replay.
- [x] Replace singleton cursor-row serialization with a transaction advisory lock and PostgreSQL sequence allocation held through commit.
- [x] Derive head and retention floor from `realtime_events`; preserve pagination, dedupe, and `ResyncRequired` behavior.
- [x] Remove `RealtimeCursorState` and generated code via Ent generation.
- [x] Keep the bounded retention policy; stale cursors return `ResyncRequired` for resource-level resync.
- [ ] Run focused realtime tests and migration validation.

## Phase 3 — Content render identity

### Task 3: Align owner identity with versioned/revisioned domain sources

**Files:** `api/internal/platform/contentrender/**`, `api/internal/ent/schema/content_render_{source,artifact}.go`, all content writers/readers in Problem, Material, Contest, Notification, generated code, migration.

- [ ] Add source registration/read tests that prove source kind, owner identity, and checksum remain bound to the exact normalized content.
- [x] Rename `OwnerRevisionID`/`owner_revision_id` to `OwnerContentID`/`owner_content_id` across source domain, repository, schemas, SQL, indexes, and migration.
- [x] Audit composite artifact FKs and lookups. Keep kind/checksum columns because composite foreign keys enforce exact source identity.
- [ ] Regenerate Ent and run content-render plus domain-writer tests.

## Phase 4 — Temporal ownership

### Task 4: Move durable operation execution to Temporal

**Files:** `api/internal/platform/operation/**`, operation registry wiring, Temporal workflow/activity packages, `api/internal/infrastructure/worker/**`, composition/config, operation API/read model and tests.

- [ ] Inventory every operation registry executor and its transaction/idempotency boundary.
- [x] Add Temporal workflows/activities that use stable workflow IDs and re-read/claim authoritative operation state transactionally before executing.
- [x] Preserve `Operation` as the query/read model and retain batch checkpoints for durable operator progress.
- [x] Remove the process-local operation claim/lease/idle polling loop and its lifecycle wiring; Temporal activities invoke one bounded batch at a time.
- [ ] Test duplicate starts, activity retry after a committed command, worker restart, and batch resume through Temporal's test environment or existing integration harness.

### Task 5: Move contest lifecycle deadlines to Temporal

**Files:** `api/internal/contest/usecase/contest_orchestrator.go`, contest lifecycle commands, Temporal workflow/activity packages, worker registration/composition/config and tests.

- [x] Replace ticker polling with workflow timers for scheduled start/end and finalization.
- [x] Use stable contest workflow IDs; each activity re-reads contest state and calls existing idempotent transactional lifecycle commands.
- [x] Preserve database authority; settlement rechecks state and waits while accepted runs or prior rating sequences remain unresolved.
- [ ] Test cancellation/reschedule, duplicate schedule requests, restart recovery, and stale timer after manual lifecycle transition.
- [ ] Keep non-business periodic reconciliation and worker heartbeats outside Temporal.

## Phase 5 — Judge capability evidence

### Task 6: Reduce only provably duplicated capability fields

**Files:** `api/internal/ent/schema/{judge_worker_capability,activated_judge_capability}.go`, `api/internal/judge/capability/**`, `api/internal/judge/adapters/driven/db/**`, Ent generated code, migration.

- [x] Trace activation fields to their writer, reader, constraint, and audit purpose.
- [x] Keep immutable probe evidence and require activation to resolve the exact proof tuple plus approved release identity.
- [x] Remove `passing`; only passing probe evidence is persisted, so row presence is the proof.
- [x] Preserve independent release manifest, approval actor/reason, state/retirement, and proof identifiers required for audit.
- [ ] Regenerate Ent and run capability activation/intake tests.

## Phase 6 — Migration and verification

### Task 7: Reconcile the desired schema and run focused/full checks

- [x] Update the current unshipped migration to the final target; do not change tracked migration history.
- [x] Regenerate Ent after schema changes.
- [ ] Run `gofmt`, focused Go package tests, schema generation/diff validation, and migration validation.
- [ ] Run the repository verification commands that are feasible in the current environment. Report exact commands and any external service limitation; do not claim unrun checks passed.
- [x] Review formatting and `git diff --check`; no unrelated files were staged or committed.

## Review focus

- Does Temporal replace the bespoke operation runner without losing authoritative DB state or idempotency?
- Can realtime cursor allocation ever publish cursor `Y` while a smaller uncommitted cursor remains invisible?
- Did deleting per-view dedupe explicitly accept retry overcount and remove the now-unneeded event path?
- Do render artifact constraints still prevent attaching output from another source/checksum?
- Can judge intake prove the same runtime/checker tuple that an operator approved?
