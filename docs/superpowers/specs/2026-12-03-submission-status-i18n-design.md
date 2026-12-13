# Submission, status, and catalog i18n design

## Intent

Simplify the submission/judging schema while preserving reliable queue delivery, repeatable rejudging, per-test results, and reward integration. Make statuses and shared catalog labels use the same i18n storage already owned by Judgify.

## Goals

- Keep one immutable submission record per user action. A duplicate idempotency key returns that record and does not enqueue or judge it again.
- Keep `request_hash` so the same key with a changed request is rejected.
- Represent each explicit judge or rejudge as a `submission_run`. A rejudge pins the latest published ProblemVersion at the time it is created. A worker retry stays on the same run and version.
- Store integer status foreign keys in Problem, Material, submission runs, and testcase results.
- Keep a three-column `statuses` catalog: integer `id`, immutable i18n-key `name`, immutable i18n-key `description`. Translation text lives in `i18n_translations`.
- Localize create/update forms for Status and existing shared catalogs. Create may choose the name/description keys; update keeps those keys read-only and changes translation values only.
- Keep testcase result rows small and immutable, with a stable one-based test number.
- Derive tenant ownership of submissions and results through their Problem relation.

## Non-goals

- Refactor Contest submission/scoring behavior. Contest-specific records remain in their current subsystem for a later change.
- Change test package storage in MinIO or its immutable checksum/version contract.
- Add per-test progress writes while a worker is judging.
- Let an administrator invent new execution semantics by adding a status row. A new state-machine transition still requires application behavior; status records only define the stable ID and localized text.
- Change the existing authorization rule: an owner can inspect their own submission; another user sees source only after solving that Problem.

## Current state

- `Submission` duplicates status in a string status, generation phase/outcome, active verdict, and timestamps. It also stores tenant, submission time, source hash, request hash, and Contest snapshots.
- Judging data is split across `JudgeSpec`, `JudgeAttempt`, `Judgement`, and `JudgeTestResult`; several records repeat tenant and immutable problem/runtime provenance.
- Problem and Material use integer status values but have no shared lookup table.
- Element, Tag, Difficulty, Level, Rank, Rarity, and Trait store i18n keys in name/description columns for seeded records. Create/update APIs and admin forms currently treat those columns inconsistently as user text.
- `i18n_translations` already stores translations by domain, key, locale, and plural form.

## Data model

### Status catalog

`statuses` contains only:

- `id INTEGER` primary key.
- `name VARCHAR` unique, immutable i18n key.
- `description VARCHAR` immutable i18n key.

Status keys identify machine-readable state semantics and also route to translations, for example `status.content.published.name` and `status.content.published.description`. Problem and Material share content statuses. Submission-run and testcase-result statuses use distinct keys. The i18n domain is selected by the owning resource and is never client-editable.

Status IDs are allocated by the database and resolved from the immutable keys. Application code must not hard-code generated IDs. Status rows used by state machines are protected from key edits and deletion while referenced. Changing wording updates translation values; changing what a state means requires an application change.

### Submissions

`submissions` contains the user action and source: `id`, `created_at`, `problem_id`, `user_id`, `language`, `runtime_key`, `source_code`, `idempotency_key`, and `request_hash`.

- No `tenant_id`: tenant is obtained through `problem_id`.
- No `submitted_at`: `created_at` is the accepted submission time.
- No persisted `source_sha256`: the immutable source is stored in this row and queue messages carry IDs, not source bytes.
- Unique `(user_id, idempotency_key)`. Same key and hash returns the existing submission/run without a new outbox event. Same key with a different hash is a conflict. A new key creates a new submission even when source text is identical.
- Contest columns are outside this shared record and are deferred to Contest refactoring.

### Submission runs

`submission_runs` is one logical execution of one submission against one immutable ProblemVersion. It is the canonical judge status and result history.

Keep only fields required for identity, reproducibility, retries/fencing, and the user-facing summary:

- `id`, `submission_id`, `run_number`, `problem_version_id`, `runtime_profile_id`, `status_id`.
- `attempt_count`, monotonically increasing `lease_epoch`, `lease_until`.
- `started_at`, `completed_at`.
- `passed_count`.
- Common creation/update timestamps where needed by the existing Ent conventions.

`ProblemVersion` already pins testset revision/package checksum, limits, checker, and reward data. `RuntimeProfile` is immutable by version, so one profile ID replaces copied runtime provenance. A new rejudge increments `run_number`, chooses the latest published ProblemVersion, and writes its run and outbox event in one transaction. Queue redelivery/retry uses the same run. An expired lease may be claimed with a higher `lease_epoch`; a worker can finalize only with its current epoch.

Status IDs represent `queued`, `judging`, and terminal contestant/system verdicts. Temporary infrastructure failures remain retryable; `system_error` is terminal only after retry policy is exhausted. Submission rows do not duplicate run status.

### Testcase results

`submission_test_results` contains `run_id`, `test_number`, `status_id`, `time_ms`, and `memory_kb`. `(run_id, test_number)` is unique. Test numbers start at one and map to the immutable ordered package pinned by `problem_version_id`. No tenant, testcase UUID/revision, group identity, execution order, raw output, or checker metadata is stored here.

The worker accumulates testcase results in memory and inserts them with the final run status in one transaction. While judging, clients see the run status only. Independent runs execute concurrently under worker limits; tests within a run retain package order and stop-on-failure semantics.

### Localized catalog writes

Use the existing `i18n_translations` table and cache-backed i18n client. The shared create contract includes immutable keys plus localized values. Create accepts a caller-designed key in the resource namespace and writes the entity plus its translations transactionally. Update omits key fields; the UI shows them read-only and writes only locale values. The resource domain is server-owned.

Apply the same contract to Status, Element, Tag, Difficulty, Level, Rank, Rarity, and Trait. Preserve each entity's business fields. In particular, `Element.code` and other codes used in reward rules remain machine identifiers and are not translated; update behavior must not silently change an identifier referenced by persisted rules.

The default locale `vi` is required on create. Other configured locales may be added or updated independently. Translation cache invalidation occurs after the database transaction commits.

## Request and result visibility

- Intake transaction: validate request; insert Submission, first SubmissionRun pinned to the latest published ProblemVersion and active RuntimeProfile; insert outbox event.
- Duplicate intake: read the existing record by user/key; compare request hash; return it without publishing another message.
- Worker: claim the run, increment attempt and fencing epoch, execute package cases, batch-persist results and terminal status, then acknowledge JetStream after commit.
- Rejudge: create a new run against the latest published ProblemVersion; keep all earlier runs and results unchanged.
- Submission owner can read their source and finished testcase results. Other users receive basic submission metadata; source becomes available only after their own accepted solve.

## Migration

Add a forward migration after the current latest migration. The repository is being rebuilt against a fresh development database, so legacy judging tables may be replaced rather than preserving the old in-flight schema. Seed stable status keys and Vietnamese/English translations. Update Problem and Material integer status columns to `status_id` foreign keys. The migration must not be applied to a database whose old submission history must be retained.

## Approaches considered

1. Keep the current many-table judge snapshot/attempt model: strongest per-worker forensic history, but repeats provenance and state across rows that the requested UI does not use.
2. Keep only Submission plus testcase results: smallest schema, but loses explicit rejudge history and cannot pin each result set to a ProblemVersion.
3. Submission + SubmissionRun + testcase results: selected. It preserves rejudge history, version pinning, retries/fencing, and per-case review with fewer records and less duplicated state.

## Acceptance

- A duplicate key/hash never creates another run or outbox message; a mismatched hash conflicts.
- Rejudge creates a new run against the latest published ProblemVersion; old runs/results remain associated with their original version.
- Worker retries reuse a run; stale lease epochs cannot finalize it.
- Problem, Material, runs, and testcase results store status IDs; status display text resolves through i18n.
- Create can set translation keys and localized content; update cannot mutate keys.
- Submission and testcase result reads scope through Problem ownership, with no duplicated tenant columns.
- Testcase result rows contain only run, one-based test number, status, time, and memory.
- Contest-specific fields remain outside the common Submission schema.
