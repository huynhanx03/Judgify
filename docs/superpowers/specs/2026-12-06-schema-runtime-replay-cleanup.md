# Schema, Runtime, and Replay Cleanup

## Goal

Close the reviewed cleanup for Material view counting, durable workflow ownership, realtime replay, content rendering, and judge capability evidence. Keep each domain's data authority clear, avoid parallel implementations of the same responsibility, and preserve the service behavior already approved in discussion.

This spec applies to the current fresh-database refactor. It does not authorize rewriting committed migrations or discarding unrelated working-tree changes. Rating contest schema remains deferred.

## Decisions

### Material view counts

- `MaterialStats.view_count` is the sole persisted aggregate.
- Remove `MaterialViewDaily` and its Ent edge, generated entity, repository methods, projection/reconciliation path, and daily-view outbox event.
- A view is counted with one atomic upsert after verifying the Material is visible to the caller.
- Counting is approximate telemetry: duplicate HTTP retries or refreshes may increment more than once. Do not retain viewer fingerprints or per-day dedupe receipts.

### Durable workflow ownership

- Temporal is the durable orchestrator for delayed business work, schedules, retries, and long-running workflows.
- Replace the custom `OperationRunner` claim/lease/idle polling loop with Temporal execution for the operations whose business execution is registered in the current operation registry. Preserve the `Operation` read model/API and `OperationBatch` checkpoint only where it still carries user-visible atomic batch progress or audit state.
- Move contest lifecycle deadlines (start/end and delayed finalization) from the in-process ticker/orchestrator to Temporal workflows/timers. Database state remains authoritative; each activity rechecks current state and uses existing transactional/idempotent commands.
- Keep NATS/outbox delivery, judge worker polling/heartbeats/lease renewal, authorization reconciliation, ephemeral ticket cleanup, and supervisor resource accounting as transport/runtime mechanics. They are not replaced by Temporal.
- Existing daily ranking and notification campaign Temporal workflows remain the model for schedule registration. Use stable workflow/schedule IDs and replay-safe activities. No second bespoke scheduler is added.

### Realtime replay

- Keep incremental replay from client cursor `X` through page cursor `Y`; a normal reconnect applies only deltas and does not reload the page.
- Retain bounded event retention. If a cursor has fallen behind the retained floor, return `ResyncRequired`; the client refreshes only the affected resource snapshot, then resumes from a new cursor.
- `RealtimeEvent` is the only replay table. Allocate a global cursor using a PostgreSQL sequence while holding a transaction-scoped advisory lock through commit. This preserves committed ordering across transactions; sequence gaps after rollback are valid and cursors are opaque, not required to be contiguous.
- Remove `RealtimeCursorState` and its singleton-row lock/update logic. Replay head/floor are derived from retained events and the sequence state. No unbounded event retention is introduced.

### Content rendering

- Keep the source registry and rendered artifact as separate records: the domain owns authored text and immutable version/revision; the registry binds owner identity, source kind, and normalized checksum; the artifact stores sanitized output plus renderer/sanitizer versions and diagnostics.
- Rename the registry's `owner_revision_id` to `owner_content_id`, because owners include both versioned and revisioned domain records. Update all writers, readers, constraints, indexes, generated Ent code, and fresh-database migration together.
- Keep artifact-to-source integrity. Remove duplicated artifact `render_source_kind` and `source_checksum` only if every current composite FK and query can be replaced with an equivalent source-ID relation plus source lookup without weakening exact-source verification. If removing them would weaken a live invariant, retain them and document the invariant in schema comments/spec rather than performing a cosmetic deletion.
- Do not copy authored Markdown into the shared registry; it remains owned by its domain version/revision.

### Judge runtime and capability evidence

- Preserve distinct responsibilities: `RuntimeProfile` and `CheckerProfile` are configuration catalogs; `JudgeWorkerInstance` is one worker boot/heartbeat/capacity; `JudgeWorkerCapability` is immutable probe evidence for an exact tuple; `ActivatedJudgeCapability` is an audited operator-approved release capability.
- Remove duplicated fields only where the activation can resolve the exact tuple from immutable proof evidence and release identity without making intake ambiguous or losing audit provenance. Keep the approved release manifest checksum, actor/reason, activation/retirement state, and proof identity where they establish an independent audit or safety invariant.
- Remove `passing` from probe evidence only if non-passing probes are not persisted and every existing query relies on the row's presence as proof. Keep negative probe evidence if it is needed for diagnostics or audit.
- Outbox/inbox delivery handles message reliability; it does not replace worker heartbeat, capability proof, or operator activation evidence.

## Non-goals

- Rating contest/rerating schema cleanup.
- Replacing NATS, outbox/inbox, or judge worker concurrency/lease mechanics with Temporal.
- Infinite realtime history or guaranteed replay after arbitrary offline duration.
- New frontend behavior beyond adapting the already-defined realtime resync contract if an existing handler requires it.
- Broad migration-history rewrite. Preserve committed migrations; change only the current unshipped feature migration sequence under the repository's fresh-database policy.

## Acceptance

- Each retained table/field has one active writer and a clear reader/invariant.
- Material views increment `MaterialStats` atomically without a receipt table or view-count outbox chain.
- Durable business operations and contest lifecycle timers are owned by Temporal; transport and high-frequency worker mechanics remain local/NATS-based.
- Realtime replay is incremental, bounded, and uses only `RealtimeEvent`; commit order cannot make a later committed event invisible behind an earlier cursor.
- Content-render ownership names and DB constraints match actual version/revision owners; artifact integrity remains enforced.
- Judge capability activation still proves an exact, currently eligible runtime/checker tuple and preserves audit history.
- Ent schema, generated code, migration DDL, repositories, workflows, and meaningful tests agree.
- No commit is created as part of this work.
