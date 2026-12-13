# Implementation plan · schema and runtime closeout

**Goal** — complete the previously approved schema refactor without reopening its business decisions, remove the remaining legacy submission/tenant contracts, repair desired-schema drift, and verify the complete API/worker/website path from a clean database.

**Spec** — [Judgify schema and runtime closeout](../specs/2026-12-05-schema-runtime-closeout-design.md). This plan supersedes the stale unchecked checklist in `2026-12-03-global-progression-contest-ranking.md`.

**Execution rule** — audit the already-dirty working tree before each change; preserve the user's existing edits. Do not implement features already present. Models remain plain data. Tests are few, meaningful, top-down; use DB integration only for transactional/concurrency/schema behavior. Do not commit unless asked.

## Phase 0 — Establish the target and protect the current work

### Task 1: Record the existing worktree and source baseline
   - Capture changed/untracked paths and avoid resetting, stashing, or staging user work.
   - Compare the new closeout spec with the current Ent schema, desired-schema emitter, generated Ent, HTTP/worker contracts, website types, and migrations.
   - Mark each requirement as `implemented`, `needs cleanup`, or `needs behavioral verification`; do not infer status from old checklist boxes.
   - **Done when:** a short source map lists exact files and every remaining task below has evidence in source.

### Task 2: Revalidate the agreed migration boundary
   - Preserve the four tracked foundation migrations already committed.
   - Confirm the untracked feature migration sequence has not been applied to a shared database before replacing only that sequence with one follow-up baseline.
   - If any feature migration has shipped, stop the consolidation and implement the approved final state as forward migrations; do not rewrite shared migration history.
   - **Done when:** implementation keeps tracked history intact and uses a safe migration path for the untracked feature sequence.

## Phase 1 — Close identity, profile, attribute, and onboarding behavior

### Task 3: Remove remaining identity/profile compatibility paths
   - Search identity API, cache keys, FE forms/types, profile readers, authorization policy, and tests for removed privacy-version fields, attribute business keys, and old suspension fields.
   - Keep `profile_public` as the single profile-discovery switch. A private account must not be discoverable through profile, submission-list, or direct-source routes; public attributes only are returned when enabled. Profile changes invalidate cached public views before a stale copy can be served.
   - Verify a user cannot change an attribute translation key on update, bypass required/type validation, or read/change admin-only attributes. Status IDs remain stable; translated names/descriptions come from the status catalog.
   - Update FE and API atomically. Do not keep old JSON fields or route aliases.
   - **Done when:** the profile switch and UUID attribute contract are the only active contracts and privacy/validation are tested through the owning HTTP/usecase boundary.

### Task 4: Verify registration-to-onboarding as one account flow
   - Exercise password and OAuth registration through account creation, offer issuance, selection, and completion. Both paths must reach the same account-owned offer after registration.
   - Verify one root plus six offered talents, exactly three distinct offered talents can be selected, invalid selections leave the offer usable, and a retry after commit returns the same completed assignments.
   - Run two offer requests and two selections concurrently for one user; database uniqueness/transaction boundaries must produce one committed offer and one result. Re-entering from another tenant returns the same account-wide traits.
   - Keep random-selection algorithm tests only if they cover weighted sampling behavior that cannot be reached clearly from the onboarding service test.
   - **Done when:** no pre-registration trait offer or tenant-scoped user trait remains and the complete password/OAuth flow is covered without plumbing-only tests.

## Phase 2 — Finish the run-centric submission conversion

### Task 5: Inventory and remove old submission contracts
   - Search active Go, SQL, events, HTTP DTOs, generated mocks, website types, and tests for `JudgeAttempt`, persisted `JudgeSpec`, `JudgementID`, `generation`, and old table names.
   - Keep only concepts still needed as plain execution metadata; rename the execution snapshot and completed evaluation to run-oriented types. Remove duplicate fields when `run_id`/`run_number` plus the immutable `submission_run_execution` projection already identify the evaluation.
   - Replace old event payload and API names with one run-oriented contract. Remove V1 compatibility readers because this closeout targets a fresh database with no old outbox data.
   - Keep `request_hash`: same idempotency key and same hash returns the prior submission; same key and different hash is a conflict.
   - **Done when:** no active code, tests, API, or FE contract references the removed persistence model; only the intended `submission_runs`, its execution projection, and per-test result rows remain.

### Task 6: Update submit, retry, rejudge, and finalization behavior through the owning entry points
   - At HTTP/usecase → repository → transaction level, verify submit writes the submission, first run, and dispatch outbox event atomically.
   - Verify repeated identical submit returns the same submission/run; conflicting reuse of the idempotency key is rejected without creating work.
   - Verify worker retry reuses a run and advances its lease epoch; a stale epoch cannot heartbeat or finalize. Verify a rejudge creates a new run pinned to the latest published problem version while a contest submission stays pinned to its contest snapshot.
   - Verify finalization writes terminal status and ordered test results once; user-facing status/history and SSE/WS read from the active run after commit.
   - Rewrite the stale SQL mock scenarios in `submission/adapters/driven/db/job_test.go`, `intake_writer_test.go`, and `infrastructure/worker/readiness_database_test.go` to assert run SQL and actual readiness semantics. Do not preserve expectations for deleted judge tables.
   - **Done when:** the top-level flow proves idempotency, epoch fencing, rejudge, per-test visibility, and atomic outbox behavior using the new run contract.

## Phase 3 — Complete global solve/reward behavior and remove transition residue

### Task 7: Make the event/inbox identity match the approved no-transition-table design
   - Use `event_id`, `solve_id` as aggregate identity, and `aggregate_version` for ordering/deduplication. Remove `transition_id`, last-transition pointers, and transition-specific checksum fields if they are only remnants of the deleted transition table; rename a hash to event/checksum terminology only if it still protects a distinct invariant.
   - Keep a tenant identifier only on an outbox envelope when required to access the tenant-owned source problem/event. The progression cursor, ledger, user solve, and aggregate statistics remain global and tenant-free.
   - Update producer, JetStream/inbox consumer, reconciliation query, ledger provenance, generated code, and event contracts atomically. No compatibility path for old payloads.
   - **Done when:** aggregate ordering and idempotency rely on one documented identity model; no removed transition table or duplicate transition identity is required at runtime.

### Task 8: Verify exact reward grants and reversal at service boundaries
   - Exercise first accepted solve → one ledger grant → global totals and per-element/difficulty/tag projections.
   - Change the reward catalog after grant; remove the final accepted run; verify reversal negates the original stored deltas, not today's catalog values. A duplicate reversal or duplicate/out-of-order event changes no balance twice.
   - Verify a second accepted run while another accepted run remains does not double grant; losing one accepted run while another remains does not reverse.
   - Verify account membership changes do not duplicate/reset solve or statistics. Verify a user-specific solved tick is computed after shared problem-cache lookup.
   - Keep replay/gap repair covered through one realistic outbox/inbox integration scenario; do not add tests that only exercise small mapper helpers.
   - **Done when:** the ledger is authoritative, the global projection is reproducible from retained events/ledger, and reversals are exact.

## Phase 4 — Remove duplicated contest tenant ownership and close contest behavior

### Task 9: Move contest-child scope to the contest root
   - Remove `TenantOwnedMixin`/`tenant_id` from `ContestProblem`, `ContestRegistration`, `ContestAnnouncement`, `ContestClarification`, `ContestContentCommand`, and `ContestContentRevision`; remove the copied `contest_tenant_id` from `RatingSequenceSlot`.
   - Add a direct `contest_id` to polymorphic content revisions so their authorization path is explicit. Validate in the owning transaction that `(owner_type, owner_id)` belongs to that contest; add the narrowest database constraints/indexes that preserve this invariant without another tenant column.
   - Update Ent hooks/interceptors, raw SQL, tenant context, authorization checks, repository queries, DTOs, and tests to resolve scope through the owning contest. Keep `tenant_id` on Contest; keep `tenant_id` on Problem/Material roots.
   - Remove duplicate tenant values from submission/event/result projections when they are not needed as source-envelope access metadata.
   - **Done when:** contest descendants cannot be read across organization boundaries, every descendant's owner is proven through `contest_id`, and no child table copies tenant ownership.

### Task 10: Audit contest fields and tables against live behavior
   - For every field/table in `Contest`, `ContestProblem`, registration, standings, announcement/clarification, and rating history, identify its live reader/writer and the invariant it protects.
   - Remove only fields/tables with no live behavior or data authority. Preserve pinned problem/testset identity, contest-specific accepted-run context, live scoring/penalty, command idempotency, immutable rating results, and correction/replay state already approved.
   - Remove residual JSON result duplication, old transition storage, and repeated child tenant fields. Keep announcement/clarification functions currently used by FE.
   - **Done when:** each retained field has one current owner and one consuming path; each removed field has no runtime/FE reader, and no business feature is lost.

### Task 11: Verify lifecycle visibility and contest scoring end to end
   - Verify contest-only problem cannot leak through practice Find/Get, ordinary submission, cached detail, or testcase package. Verify contest-authorized read still sees the pinned snapshot.
   - Verify a published practice problem attached to an active contest is hidden only while an owning contest is draft/upcoming/running; after all active contest links end/cancel, practice access returns automatically. An archived/unpublished problem remains hidden.
   - Verify contest submissions use the same `submission_runs` worker; contest priority does not starve regular work. Standings are live, have no freeze, rank by approved score/penalty/time rules, and rebuild when authoritative run results change.
   - Verify ending a contest drains already-accepted official work before rating finalization; rating history applies once in deterministic order and rerating repairs later results.
   - **Done when:** both practice and contest access/scoring paths satisfy the approved behavior without an extra `public_at` field.

## Phase 5 — Finish daily rankings and schema fidelity

### Task 12: Make ranking indexes part of the desired schema
    - Add the three partial source indexes currently present only in `20261203120000_global_daily_rankings.sql` to the desired-schema emitter: total EXP, rating, and `(element_id, exp DESC, user_id)` for active rows.
    - Keep the ranking-slot primary key `(board, position)`, unique `id` lookup, deferred `(board, user_id)` uniqueness, range checks, and the maximum of 70 rows in generated desired DDL.
    - Verify index predicates and names match exactly between desired schema and baseline migration. Do not create duplicate indexes from both Ent and raw DDL.
    - **Done when:** a fresh desired-schema dump includes every index needed by the ranking query, and baseline drift verification sees no untracked DDL.

### Task 13: Add top-down ranking behavior coverage
    - Handler/usecase: accept boards 1–7; reject missing/out-of-range boards; preserve repository errors; return a stable empty array; expose no `updated_at`.
    - DB integration: seed ties and more than ten users for all board inputs; verify deterministic `score DESC, user_id ASC`, correct element mapping, private profiles still included, inactive/deleted users filtered, and fewer than ten results when eligible users are insufficient.
    - Refresh integration: all seven boards publish atomically; slot swaps satisfy deferred uniqueness; shrink/empty results delete excess slots; retrying the same or older day is a no-op; a failed transaction leaves the previous snapshot and receipt intact.
    - Temporal: assert stable schedule ID, daily midnight cron, `Asia/Ho_Chi_Minh`, Skip overlap, catchup policy, and idempotent bootstrap. Use Temporal's test environment where practical; avoid tests of constants alone.
    - **Done when:** ranking has actual handler, database, and scheduler behavior coverage; source index plan is verified with `EXPLAIN` on representative data.

## Phase 6 — Produce the clean initial database and regenerate contracts

### Task 14: Consolidate the fresh-database migration baseline
    - Preserve tracked foundation migrations. After schema changes are final, replace only the untracked, unreleased feature migration sequence with one clean follow-up baseline generated from the approved desired schema; inspect the SQL manually.
    - Confirm the feature baseline creates no old judge/transition/projection tables, no duplicate contest-child tenant IDs, and includes required status seeds, constraints/indexes, ranking DDL, views, triggers, and grants not already provided by the foundation.
    - Apply the full tracked foundation plus feature baseline to an empty local PostgreSQL and verify generated Ent schema against it. Do not rely on application startup to create or mutate schema.
    - **Done when:** Atlas hash/validate, migration inventory, and database baseline checks pass from an empty DB without rewriting tracked migration history.

### Task 15: Regenerate and remove all active legacy references
    - Run the repository Ent/mock generation targets after schema/contracts settle. Update API schemas/OpenAPI, generated contract artifacts if present, FE DTO/Zod/types/services, seed/reference data, architecture tests, and worker registrations.
    - Search active code, SQL, FE, tests, and generated code for old entity/field/table names. Classify each remaining hit; only comments explaining a removed migration are acceptable. No alias or fallback remains.
    - **Done when:** clean generation leaves no unexpected diff and no active legacy reference remains.

## Phase 7 — Full verification and close the ledger

### Task 16: Run the required verification from the clean baseline
    - First: `make verify-generated`, `make verify-migrations`, and `make verify-database-baseline`.
    - Then: `make test-unit`, `make test-integration`, `make test-race`, and `make test-frontend`.
    - Finally: `make verify-contracts` and `make verify` (or the exact current aggregate command if Makefile ownership changes during implementation). Run integration against the shared PostgreSQL test container once per suite, not one newly created container per test.
    - Fix failures by tracing the owning behavior; do not weaken an assertion simply to make a stale expectation pass.
    - **Done when:** every required command completes successfully from an empty DB and there are no skipped integration cases in the required suite.

### Task 17: Update the SDD ledger and report
    - Replace the old umbrella TODO with the exact completed phases and verification evidence. Record any environment-dependent command and its result explicitly.
    - Report remaining work only if a concrete blocker remains; do not label schema work complete based solely on a successful build.

## Final acceptance checklist

- [x] Run-centric source/API/events/FE only; no old judge tables or compatibility types in active code.
- [x] One global solve/reward/statistics record per account/problem with exact, idempotent reversal.
- [x] Contest-owned child records resolve tenant through contest; contest-only problems are hidden/released by lifecycle.
- [x] Seven daily top-ten boards are atomic, bounded, scheduled, indexed in desired schema, and have meaningful behavior tests.
- [x] Tracked foundation migrations plus one clean feature baseline create the intended schema from an empty database.
- [x] Generated code and all unit/integration/race/frontend/contract verification pass.
- [x] Worktree changes remain unstaged and uncommitted unless separately requested.
