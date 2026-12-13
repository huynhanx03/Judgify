# Judgify schema and runtime closeout

## Purpose and authority

This is the implementation contract for finishing the already-approved identity, onboarding, submission, progression, contest, and ranking refactor. It does not ask to revisit their product decisions. It supersedes unchecked boxes and contradictory implementation notes in [the earlier master plan](../plans/2026-12-03-global-progression-contest-ranking.md), and clarifies the approved design in [the earlier design](2026-12-03-global-progression-contest-ranking-design.md).

The latest decisions from the user take precedence over older code and docs. This plan assumes the previously agreed **fresh database with no legacy data to preserve**. Preserve the tracked foundation migrations already in Git history. Remove old runtime/schema/API contracts instead of adding compatibility aliases. Once the target is final, consolidate only the untracked, unreleased feature migration sequence into one clean follow-up baseline migration after the tracked foundation. Never rewrite migration files already applied in a shared environment; if any feature migration has shipped, use forward migrations instead.

## Goal

Finish a clean, run-centric and account-global domain model, then prove the checked-in code, Ent schema, initial database schema, API, worker, and website agree.

## Approved product and data rules

### Identity, profile, attributes, and onboarding

- Accounts and authentication are global. `users` owns username, numeric `status_id`, `security_version`, and the user-controlled `profile_public` switch, plus common identity/timestamp/soft-delete fields.
- A private profile is not publicly discoverable. When public, only attributes whose definition is public are returned. Another user still cannot read source code or submission details unless the existing authorization rules permit it. Profile privacy does not hide a user's eligible contest standing or public ranking entry.
- Attribute definitions are identified by UUID, not a mutable business key. They own `kind`, `data_type`, `required`, `label`, `description`, `visibility`, `user_editable`, `display_order`, `status_id`, validation, and version. Translation keys are selected on create and immutable on update; updates change translation content only. Values reference `(user_id, attribute_id)`.
- Registration completes before onboarding. Password and OAuth registration converge on the same account-owned offer. A committed offer contains one root trait and six ordered talent choices; the user chooses exactly three. A retry or concurrent tab returns the same offer/result. The four chosen traits are account-wide and never receive a tenant ID.
- The already-approved user status/attribute status catalog has exactly numeric `id`, i18n-key `name`, and i18n-key `description`. IDs are stable code-owned values. Display strings are not stored as state values.

### Submission and evaluation

- A submission is the user's immutable source/action and idempotency identity. `request_hash` distinguishes a legitimate retry from reuse of the same idempotency key for a different request.
- `submission_runs` is the only durable evaluation record. A retry reuses its run and increments its lease fencing epoch; a rejudge creates a new run pinned to the latest published problem version. A contest run remains pinned to that contest's problem/testset snapshot.
- `submission_test_results` stores the ordered result of each completed test for a run. Test input and expected output stay in the immutable object-storage test package.
- The run's numeric status is the canonical queued/judging/final verdict. An old worker or duplicate delivery cannot finalize a run after its fencing epoch is stale. Run state, per-test rows, the active solve pointer, and resulting outbox event commit atomically where they form one business change.
- The old persisted `judge_attempts`, `judge_specs`, `submission_judgements`, and `judge_test_results` model is removed. No old API response, event payload, port, mapper, mock, or FE type remains as a compatibility layer. Run-oriented code uses `run_id` and `run_number`; the immutable execution plan is a value/projection, not a second persisted evaluation.
- A new database is the compatibility boundary: publish the new run-oriented event contract and remove old payload consumers. No V1 reader is retained solely for data that the approved fresh-database plan discards.

### Global progression and reversible rewards

- One `(user_id, problem_id)` solve projection exists globally, independent of the user's current or future organization membership. User statistics, element EXP, difficulty statistics, tag statistics, ranking, and reward ledger are account-wide.
- A solve becomes effective only from the current accepted run. Rejudge changes the active run; a reward is granted on the first effective solve and reversed only when the last accepted run is no longer effective.
- The append-only progression ledger is the accounting authority. A grant stores the exact EXP/element/difficulty/tag deltas and rule revision used at grant time. Reversal negates those stored deltas; it never recomputes from today's reward catalog. One original grant can be reversed once.
- Outbox event ID and aggregate version are the durable event identity. Inbox/cursor state makes duplicate and out-of-order delivery safe; the removed solve-transition table is not recreated under another name. Keep the source tenant only where required to authorize or read the tenant-owned source event; it must never scope or duplicate account-global progression rows.
- Find-problem responses may show the current user's solved tick, but that user-specific field must not leak into a shared problem cache entry.

### Contest and ownership

- A contest belongs to one organization. Problem and Material are the tenant-owned content roots. Contest children resolve their scope through their parent `contest_id`; they do not repeat `tenant_id` merely to filter or authorize a child row.
- A contest links already-created Problems. It pins immutable problem and testset versions for judging. During draft/upcoming/running, an attached problem is hidden from practice search, direct practice reads, ordinary submission, and ordinary testcase-package lookup. It is readable through the permitted contest path. When every owning contest ends, is cancelled, or is removed, an eligible published problem becomes available to practice automatically. **Do not add `public_at`; visibility is derived from contest lifecycle.** Archived/unpublished problems remain hidden.
- Contest and registration use numeric shared status IDs. Registration, admission, capacity, and authorization are checked at the database/business boundary, not trusted from FE fields.
- Contest and practice submissions use the same run/sandbox/finalization path. Contest jobs receive priority while regular jobs retain reserved capacity. A valid contest submission records its contest context and server-received elapsed time/sequence.
- Standings are live; there is no freeze. Per-problem score and penalty are derived from the current official submissions. Contest finish closes intake, drains already-accepted official runs, then finalizes results and applies the rated-contest result in stable contest order. Keep official rating history and the already-approved rerating/replay guarantees. Do not add duplicate JSON result copies or duplicate tenant columns to result/standing rows.
- Keep announcement/clarification behavior that is already in use. Remove duplicate state or command history only when the shared audit/receipt path fully replaces it. Do not delete an active contest capability merely to reduce a file/table count.
- Remove copied tenant identity from all contest-owned rows, including `contest_tenant_id` on rating sequence slots. For polymorphic content revisions, store a direct contest owner identity and enforce that it matches the announcement/clarification in the transaction and database constraints. All reads and writes scope through that contest. Keep `tenant_id` on the contest root.

### Rankings

- There are seven fixed numeric boards: total EXP, rating, and the five elements. A board read returns at most ten persisted entries. The public contract is `POST /rankings/find` with a numeric board; no pagination, personal-rank endpoint, or public `updated_at` is added.
- A stable Temporal Schedule refreshes all seven boards once daily at midnight `Asia/Ho_Chi_Minh`. The database is authoritative. The refresh builds all candidates from one consistent source snapshot, serializes publishers, replaces all slots and writes the per-day receipt in one transaction. Retries for a committed/older day are no-ops. A failed refresh leaves the last complete snapshot readable.
- A user who becomes inactive/deleted is filtered immediately on read; the response may contain fewer than ten entries. Remaining positions are compacted in the response. A private profile may remain on the board.
- The persistent bound is 70 rows total. Board/position and board/user uniqueness, score and range checks, and source indexes are part of the desired schema, not just one migration file.
- `updated_at` remains internal to storage. The API and website do not expose or render it.

## Source audit at the start of closeout

The following features already exist in the working tree and must be preserved rather than implemented again:

| Area | Present in source | Closeout state |
|---|---|---|
| Identity/profile/attributes | Numeric user status, security version, profile switch, UUID attribute definitions, required flag, public-profile readers and mutations | Behavior exists; complete scenario verification and remove any stale privacy/key contract discovered by the full-reference search |
| Onboarding | Account-owned offer and user-trait assignment; no tenant field on assignments | Behavior exists; verify password/OAuth, retry, and concurrent selection paths |
| Progression | Global solve/stat schemas, reward ledger, outbox replay, inbox cursor; solve-transition tables were removed | Verify reversal/idempotency and remove redundant transition/judgement vocabulary left in payloads/cursors |
| Submission | One physical `submission_runs` evaluation; execution view and test-result rows; old physical judge tables are dropped by the latest migration | Core persistence exists; three test files still assert old `judge_attempts`/`judge_specs` SQL, and domain/event contracts retain old terminology |
| Contest | Numeric contest and registration statuses, normalized per-problem result, contest-only problem visibility derived from lifecycle | Core behavior exists; seven contest-owned schemas/rows still copy tenant ownership; audit snapshot duplication and tenant-scoped queries |
| Ranking | Seven-board SQL, top-ten read/write, Temporal schedule/bootstrap, HTTP route and website integration | Daily ranking behavior tests are absent (separate rank-catalog CRUD tests exist); partial source ranking indexes are in migration only, not in desired-schema source |
| Verification | API build, generated code, Atlas migration validation/inventory, and diff checks passed in the previous implementation turn | Unit, integration, race, and full frontend/contract verification have not established closeout; do not claim the refactor fully passes until they run |

The old `2026-12-03` master plan is not a source of unfinished work. Its implementation checklist predates the current tree. In particular, the old instruction to add `public_at` is explicitly rejected by this spec.

## Migration and compatibility policy

- Use the approved fresh-database path while preserving tracked history. Keep the committed foundation migrations unchanged; consolidate the untracked, not-yet-released feature sequence into one clean follow-up migration generated from the approved desired schema. That migration must create only the target feature tables, constraints, views, indexes, triggers, grants, seed catalog rows, and required reference data not already created by the foundation.
- Do not carry forward compatibility columns/tables, migration-only legacy views, or payload readers for the old design. Do not edit any migration already tracked, released, or applied to a shared environment. If an untracked feature migration has shipped, stop before consolidation and use forward migrations instead.
- After consolidation, `make migrate-clean` is a local destructive developer operation only. Recreate a fresh database and validate the tracked foundation plus feature migration through the repository's normal migration command. Do not auto-generate schema from application startup.

## Definition of done

1. Ent desired schema and the clean initial migration represent the same final state. The database contains no old judge tables, solve-transition table, duplicated tenant IDs on contest children, or obsolete ranking projection tables.
2. Runtime code, generated code, API contracts, outbox payloads, FE types, tests, and active SQL use the run-centric and global-progression contracts only. Old compatibility types/routes/readers are absent; historical names may appear only in deleted-history documentation if migration history is later archived.
3. Cross-tenant tests prove one account retains one trait set, one solve/reward history, and one global statistic set; contest content remains isolated by its owning contest/organization.
4. Reward reversal is exact and idempotent even after the catalog changes. Stale judge workers and duplicate messages cannot alter current results.
5. All seven rankings publish atomically, retry safely, remain bounded to top ten per board, and expose no freshness timestamp.
6. Meaningful top-down tests cover the critical flows. `make verify` and migration/database verification pass from a clean database. No claims of test success are made until those commands actually run.
