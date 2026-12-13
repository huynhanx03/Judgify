# Unified command receipts and outbox design

## Intent

Reduce Judgify's receipt tables to one generic `command_receipts` table. Keep `outbox_events` as the single table for committed integration events and delivery retries. A receipt replays a command result to its caller; an outbox row delivers an event to another system.

## Goals

- Store retry/replay records for authentication, recovery-contact, and operation-control commands in one table.
- Keep business mutation, receipt, and any emitted outbox event in the same database transaction.
- Preserve encrypted recovery of login and refresh responses.
- Make expiration policy specific to receipt type; allow durable operation-control receipts.
- Preserve request-key conflict detection and safe concurrent retries through unique indexes.
- Keep the outbox delivery state machine and `SKIP LOCKED` worker behavior independent from request replay.

## Non-goals

- Do not merge receipts and outbox rows into one table.
- Do not remove business-level uniqueness/idempotency data that belongs to the business record, such as submission identity, unless implementation proves it is redundant.
- Do not merge `audit_logs`, `operations`, `auth_sessions`, or `auth_refresh_tokens` into the receipt table.
- Do not add a general receipt abstraction to read-only requests.

## Existing state

Judgify currently has five receipt-named tables: `auth_refresh_receipts`, `auth_session_issuance_receipts`, `auth_session_command_receipts`, `recovery_contact_command_receipts`, and `operation_control_receipts`. Their data shapes differ: some retain encrypted response bytes, some store request fingerprints and command outcomes, and operation-control receipts retain versioned results and audit identifiers.

`outbox_events` is already one shared table with its own pending/leased/published/dead lifecycle. Material command replay currently reads an event row as its receipt; this coupling should move to `command_receipts`. Submission intake currently uses its submission row as the idempotency record and remains domain-owned.

## Approaches

1. **Keep specialized receipt tables.** Strongest table-specific foreign keys and checks; retains repeated storage and repository patterns.
2. **One generic receipt table.** One shared idempotency and replay contract; moves type-specific result validation into Go and uses typed payloads for differing results.
3. **Use the outbox as the receipt store.** Fewer tables, but ties client replay retention to event delivery and mixes two independent lifecycles.

**Selected: approach 2.** It matches the goal of reducing receipt-table sprawl while keeping the event relay independent. Approach 3 is excluded because published-event retention and command-replay retention have different policies.

## Proposed `command_receipts` envelope

Use common indexed fields for identity and concurrency, with a typed result payload for per-command data:

- `id`
- `receipt_type` — stable, versioned command/result kind
- `scope_type`, `scope_id` — the identity within which the idempotency key is unique
- nullable `tenant_id` — preserves tenant ownership for operation-control receipts; global identity receipts remain tenantless
- `idempotency_key`
- `request_fingerprint`, nullable `fingerprint_key_id` — detects reuse of a key with a different request and supports fingerprint-key rotation
- `result_payload` for non-sensitive results, or `response_ciphertext` plus `encryption_key_id` for sensitive replay results
- `created_at`, nullable `expires_at`, nullable `recovered_at`, nullable `erased_at`
- nullable `audit_id` for operation-control receipts, with a unique partial index

Enforce that exactly one result representation is present and that sensitive payloads carry a key ID. A null `expires_at` means the receipt is retained according to its owning domain's durable-history policy. Type-specific payload decoding, validation, and uniqueness rules that cannot be represented by the common index stay in the owning Go use case/repository.

The primary lookup index is unique on `(receipt_type, scope_type, scope_id, idempotency_key)`. Add an index for non-null `expires_at` cleanup. Operation-control receipts keep their audit ID uniqueness. The generic scope ID is intentionally polymorphic and has no per-domain foreign key; the command transaction verifies its domain reference before inserting. Tenant-aware repository methods must constrain tenant receipts to the active tenant and global identity receipts to their exact user/session scope.

Database mutation guards preserve the current append-only rule for `operation_control` receipt rows while allowing expiry cleanup and encrypted-response erasure for the other receipt types. `TRUNCATE` remains unavailable to runtime roles.

## Transaction and worker behavior

For a command that needs replay safety, the owning transaction writes the domain change and receipt atomically. It appends an outbox event in that transaction only when another system must receive an event. The HTTP response is returned after commit. On retry, the service looks up the scoped key, compares the request fingerprint, then returns the stored result or a conflict.

The outbox worker continues to claim only eligible event rows with `FOR UPDATE SKIP LOCKED`, publish them, and record published/retry/dead state. Receipt reads use the unique lookup index; request handling does not lock or scan the whole receipt table. Expired receipt cleanup runs in bounded batches.

## Migration and implementation notes

- Add a forward migration; do not edit migrations already present in shared history.
- Backfill all five existing receipt tables into `command_receipts`, preserving key scope, request fingerprints, encrypted bytes, key IDs, expiry/recovery/erasure markers, operation result data, and audit IDs.
- Update Ent schema and regenerate Ent code, then switch repositories and cleanup paths to the unified table.
- Change material replay to use `command_receipts`; leave `outbox_events` exclusively responsible for event delivery.
- Keep submission's existing domain-level idempotency record unless code review shows it duplicates a command receipt without serving a separate business constraint.
- Remove the old receipt tables only after all reads and writes use the unified table, old application instances are drained, and the migration has preserved their data.

## Trade-offs

- Fewer tables and one shared receipt lookup/cleanup path.
- Type-specific fields become a versioned payload validated by Go; database-level foreign keys from receipts to users, sessions, tokens, and operations are not retained.
- Tenant ownership and operation-control append-only protection remain enforced through the common `tenant_id` field, scoped repository methods, and a receipt-type-aware database guard.
- Sensitive response recovery remains encrypted and short-lived; ordinary command results can use JSONB.
- Receipt and outbox storage stay separate, so retries from a client do not depend on broker delivery or event retention.
