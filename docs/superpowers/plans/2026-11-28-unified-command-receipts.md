# Unified Command Receipts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use `superpowers:executing-plans` to implement this plan task-by-task.

**Goal:** Consolidate command replay data into one `command_receipts` table while keeping `outbox_events` dedicated to event delivery.

**Architecture:** Add a shared receipt envelope with typed JSON result metadata and a separate encrypted response field for sensitive replay data. Backfill the five existing receipt tables and material command replay records, then move identity, operation-control, material, and cleanup repositories to the shared table. Keep tenant scoping and operation-control append-only behavior enforced at the database and repository boundaries.

**Tech Stack:** Go, Ent, PostgreSQL, Atlas SQL migrations.

**Spec:** `docs/superpowers/specs/2026-11-28-unified-command-receipts-design.md`

## Global Constraints

- Keep `outbox_events` separate and preserve its existing delivery state machine.
- Preserve idempotency scopes, request-fingerprint checks, sensitive-response encryption, expiry, recovery, and erasure behavior.
- Preserve operation-control tenant isolation and append-only behavior in the unified table.
- Backfill existing receipt and material replay data before dropping source tables; do not rewrite applied migrations.
- Do not change submission's domain-level idempotency record.
- Do not add or run tests for this change; user requested skipping tests for speed.

## Review Focus

- A retry with the same scope/key and same fingerprint returns its stored result; a conflicting request remains rejected.
- Concurrent duplicate commands still rely on database uniqueness and do not apply a business mutation twice.
- Sensitive issuance and refresh replay bytes stay encrypted, recoverable only during their current window, and erasable after expiry.
- Operation-control and material receipts cannot be read through another tenant's scope; global identity receipts stay tenantless and are queried only through exact user/session/token scopes.
- Operation-control receipts remain immutable while eligible non-operation receipts can be cleaned up in bounded batches.
- Material command replay reads a receipt even after the corresponding outbox event is published or pruned; event delivery stays independent.

---

### Task 1: Define the shared receipt schema and migrate existing data

**Files:**
- Create: `api/internal/ent/schema/command_receipt.go`
- Remove after repository cutover: `api/internal/ent/schema/auth_refresh_receipt.go`, `auth_session_issuance_receipt.go`, `auth_session_command_receipt.go`, `recovery_contact_command_receipt.go`, `operation_control_receipt.go`
- Modify: `api/internal/ent/schema/auth_refresh_token.go`, `auth_session.go`, `user.go`, `onboarding_trait_offer.go`, `operation.go`
- Create: `api/migration/20261128000000_unified_command_receipts.sql`
- Modify: `api/migration/atlas.sum`, `api/internal/ent/migrate/inventory/inventory.go`, `api/cmd/migrate/inventory.go`
- Regenerate: `api/internal/ent/generate/**`

**Interfaces:**
- `CommandReceipt` stores `receipt_type`, `scope_type`, `scope_id`, optional `tenant_id`, `idempotency_key`, optional fingerprint and key ID, typed non-sensitive `result_metadata`, either `result_payload` or encrypted response plus key ID, timestamps, and optional `audit_id`.
- The main unique key is `(receipt_type, scope_type, scope_id, idempotency_key)`; add expiry and operation audit ID indexes plus partial metadata indexes for issuance/refresh resource IDs. Receipt scopes preserve each existing idempotency boundary.
- Typed scope examples: refresh token, login pre-session or OAuth ticket, user session command, user recovery-contact command, operation, and material command.
- The Ent tenant interceptor treats `operation_control` and `material_command` rows as tenant-owned (material receipts inherit `outbox_events.tenant_id`); identity receipt types remain tenantless. Typed repositories add the corresponding tenant or user/session/token predicate.

- [x] Add the Ent schema and indexes for the shared receipt envelope; remove old entity edges that exist only to model the receipt tables.
- [x] Add a forward migration that creates the shared table, backfills all five receipt tables and existing material command events, preserves encrypted bytes/fingerprints/tenant IDs/audit IDs, then drops the old receipt tables after source rows are copied.
- [x] Add the type-aware mutation guard: operation-control rows reject update/delete; other expired receipt types permit their documented erasure or bounded cleanup; runtime roles cannot truncate the table.
- [x] Regenerate Ent and update the migration inventory/checksum from the new forward migration.

### Task 2: Move identity replay and cleanup to shared receipts

**Files:**
- Modify: `api/internal/identity/adapters/driven/db/refresh_rotation.go`
- Modify: `api/internal/identity/adapters/driven/db/session_issuance_receipt.go`
- Modify: `api/internal/identity/adapters/driven/db/session_management.go`
- Modify: `api/internal/identity/adapters/driven/db/recovery_contact.go`
- Modify: `api/internal/identity/adapters/driven/db/receipt_cleanup.go`

**Interfaces:**
- Existing identity repository ports remain unchanged; repository methods map each command to a fixed receipt type and scope.
- Identity receipt reads/writes use narrow methods that always include the receipt type and exact user/session/token scope; no unscoped generic receipt query is exposed to handlers.

- [x] Replace specialized Ent queries and writes with shared receipt reads/inserts inside the existing business transactions.
- [x] Preserve fingerprint comparisons, encrypted issuance/refresh recovery, key IDs, and conflict mapping; session/token/offer IDs remain protected by their owning entity primary keys and the same transaction.
- [x] Consolidate cleanup selection into bounded `FOR UPDATE SKIP LOCKED` batches by receipt type; erase ciphertext where required and delete only receipt types whose policy allows deletion.

### Task 3: Move operation-control replay to the shared table

**Files:**
- Modify: `api/internal/platform/operation/ent_repository.go`
- Modify: `api/internal/ent/tenant_isolation.go`
- Modify: `api/internal/ent/schemaextras/append_only.go`
- Modify: `api/internal/ent/schemaextras/append_only_acl.go`

**Interfaces:**
- Operation control continues using its existing repository API and request hash.
- Every query/insert includes `receipt_type = operation_control`, operation scope, and the active `tenant_id` predicate; result projection, action/version data, actor IDs, and `audit_id` move into shared receipt metadata/columns.

- [x] Switch the advisory-lock replay query and insert to `command_receipts` without changing the transaction lock order.
- [x] Preserve per-operation idempotency uniqueness, unique `audit_id`, tenant filtering, and immutable operation-control rows under the type-aware trigger.
- [x] Remove the old operation-control entity from tenant ownership and the old append-only table catalog; route tenant scoping through the new receipt-type-aware interceptor and repository predicates.

### Task 4: Separate material command replay from outbox delivery

**Files:**
- Modify: `api/internal/material/adapters/driven/db/production.go`
- Modify: `api/internal/material/usecase/production.go`
- Modify: `api/internal/ports/material.go` only if the existing repository contract cannot persist a receipt atomically
- Modify: material transaction/event persistence adapter files that append draft, slug, or lifecycle events

**Interfaces:**
- `LoadCommandReceipt(context.Context, uuid.UUID)` continues returning `entity.MaterialCommandReceipt` to the use case.
- Each command transaction writes its receipt and, where required, its `outbox_events` row in the same commit.

- [x] Replace `GetOutboxEvent(commandID)` replay lookup with a `material_command` receipt lookup.
- [x] Persist the current event identity, aggregate/version, request hash, and replay payload in the receipt; keep `outbox_events` exclusively for delivery.
- [x] Ensure retries do not depend on outbox retention or delivery state.

### Task 5: Remove stale generated references and finish the cutover

**Files:**
- Modify generated Ent files under `api/internal/ent/generate/**` through code generation only.
- Modify: `api/internal/ent/migrate/inventory/inventory.go`, `api/cmd/migrate/inventory.go`, and any schema contract documentation that names the removed tables.

- [x] Remove obsolete receipt entity imports and generated entities after Tasks 2–4 use `CommandReceipt` exclusively.
- [x] Update the checked migration inventory and checksum so the unified table is the only receipt table in the schema catalog.
- [x] Review the final diff for data-preserving backfill, migration deployment ordering, and accidental changes to the user's unrelated working-tree edits.

## Execution notes

- The migration is a coordinated cutover: stop old application instances before applying the migration that drops the old tables, then deploy/start the new application version.
- Preserve user changes already present in the working tree; limit edits to the files listed above and directly required call sites.
- Do not run test suites. Use formatting, Ent generation, migration validation, and diff review only if needed to complete code generation safely.

## Completion

- Ent generation completed successfully. The forward migration checksum was refreshed, `git diff --check` passed, and no obsolete receipt references remain in non-test runtime code.
- Tests were not run per the approved constraint. The final targeted package build was stopped after prolonged compilation without output; build success is therefore unverified for the final regenerated tree.
- The migration has not been applied to a database. Apply it only during the coordinated cutover described above.
