# Problem Single-State Design

## Intent

Keep one current Problem record and one immutable history row per saved state. The browser owns unsaved edits. Saving publishes the new current content immediately; archiving hides it. A historical version can be restored by writing its content as a new version.

## Decisions

- Identify a Problem by UUID. Remove its slug from persistence, HTTP contracts, contest snapshots, and website forms.
- `status` is an integer: `0 = published`, `1 = archived`. Public reads and submissions require exactly `0`. Archiving and restoring are explicit transitions.
- `Problem.version` is the optimistic concurrency token. Every content or status mutation checks the caller's expected version, increments the token, and writes a matching immutable history row. Submission counters do not change it.
- `ProblemVersion` is the history table. It stores a complete snapshot for one `(problem_id, version)` and is the source for rollback. Rollback copies the selected snapshot into current state as `current_version + 1`; it preserves the current archive/publish status.
- Keep only actual Tag and Element IDs in the Problem relations and version snapshot. Remove `tag_mapping_id`, `element_mapping_id`, and mapping-version identity: they refer to no domain tables and duplicate identity already provided by the Problem version.
- Keep reward facts (difficulty values, selected taxonomy IDs/labels/weights and reward inputs) frozen in each ProblemVersion and checksum that snapshot. Do not store synthetic mapping IDs in it.
- Store hidden and sample testcases as immutable checksum-addressed packages in object storage. ProblemVersion stores package SHA-256 and testcase count. JudgeSpec pins the package digest and all execution configuration used by a submission.
- Keep execution limits, checker key/version/config, and allowed runtime keys because the judge needs them. Remove fields only when they duplicate the selected status/version or counters.
- `ProblemStats` owns `submission_count` and `accepted_count`, keyed only by `problem_id`. Its writes do not touch Problem content/version timestamps. Tenant scope is enforced through the owning Problem.
- A rendered artifact is immutable and belongs to the saved version. The shared `ContentRenderSource` keeps its generic owner identity; for Problem content, that owner ID is the `ProblemVersion.ID`. Problem and ProblemVersion select the current/exact artifact. Rendering continues to sanitize Markdown before it is served.
- Archive replaces Problem soft-delete. Do not expose hard delete in this change.
- Audit and outbox remain operational history; they are not a substitute for content snapshots.

## Current Problem Fields

Keep the shared UUID, tenant, created/updated timestamp, and optimistic `version` fields, plus:

| Field | Purpose |
| --- | --- |
| `author_id` | Owner/editor attribution |
| `title`, `description` | Current problem statement projection |
| `difficulty_id` | Current difficulty relation |
| `status` | Published or archived |
| `cpu_time_limit_ms`, `wall_time_limit_ms` | Runtime and whole-attempt time bounds |
| `memory_limit_kb`, `output_limit_bytes`, `process_limit` | Sandbox resource bounds |
| `checker_key`, `checker_version`, `checker_config` | Output comparison policy |
| `allowed_runtime_keys` | Languages/runtimes accepted for this problem |
| `test_package_sha256`, `test_count` | Immutable current test package identity |
| `render_artifact_id` | Sanitized artifact selected for current statement |

Problems relate to actual Tag IDs; each Tag relates to its actual Element IDs. A ProblemVersion snapshots those IDs and the reward facts needed to reproduce scoring. No synthetic mapping rows or random mapping UUIDs are needed.

## ProblemVersion Fields

Each immutable row has `id`, `problem_id`, `version`, the full restorable content/configuration snapshot, `created_by`, `created_at`, and a content checksum. The content snapshot includes the title/statement, difficulty and taxonomy IDs plus frozen reward facts, all judge limits/configuration, testcase package digest/count, and render source/artifact identity. `(problem_id, version)` is unique. Tenant ID is obtained through the owning Problem.

## ProblemStats Fields

`problem_id` (primary key), `submission_count`, and `accepted_count`; both counters are nonnegative BIGINT values and accepted count cannot exceed submissions.

## Behavior

1. The editor creates a private archived shell so it has a stable Problem ID, then sends the complete authoring form through Save. The first complete Save stores the immutable testcase package, sanitized render artifact, published Problem state, and its immutable version in one database transaction. If Save fails, the shell remains archived and can be retried; public reads and submissions never expose it. External package upload may leave an unreferenced object if the transaction fails; collect it only after a grace period and reference check.
2. Save validates the complete request, compares expected version under a row lock/CAS, stores the immutable package/artifact, replaces current selections, increments version, and inserts a complete ProblemVersion atomically. New saved content is immediately public when status is published.
3. Archive/restore compare expected version and create a new immutable state version so stale editors cannot overwrite a visibility transition. Restore republishes the current archived content unchanged; it does not select an older version. Each transition records its reason in audit and appends an outbox event in the same transaction.
4. Rollback selects an authorized historical version, checks expected current version, restores its content/package/render references, preserves current status, and creates a new monotonically increasing version. Existing submissions and contest snapshots remain pinned to their original JudgeSpec/package/version.
5. Submission and acceptance counters update `ProblemStats`, independently from the content row.
6. Public lookup is by UUID; archived Problems are not returned or accepted for new submissions.

## Constraints and Non-Goals

- This is a schema/API refactor for the clean database workflow; no data backfill or compatibility layer for old Problem rows is required.
- Keep contest snapshots immutable. Update their Problem identity from revision/slug naming to version UUID/package checksum where needed; do not change contest scheduling or scoring semantics.
- Do not put testcase bytes in PostgreSQL or load them into Problem rows.
- Do not put one-off request state or business logic in Ent schema/model types.
- No commit or push.

## Research References

- PostgreSQL row-lock semantics: [Explicit Locking](https://www.postgresql.org/docs/current/explicit-locking.html).
- PostgreSQL constraints and `NOT NULL`: [Constraints](https://www.postgresql.org/docs/current/ddl-constraints.html).
- HTTP conditional updates can use `If-Match`/ETag when the API adopts that contract: [RFC 9110, If-Match](https://datatracker.ietf.org/doc/html/rfc9110#section-13.1.1).
- S3 conditional writes help preserve checksum-addressed object immutability: [Conditional writes](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes.html).
