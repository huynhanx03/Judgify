# Problem and Test Package Design

## Goal

Make problem authoring and judging easier to maintain while keeping every accepted submission reproducible. A problem is mutable current state. Test inputs and expected outputs live in an immutable content-addressed package in S3-compatible object storage.

## Decisions

- PostgreSQL owns the current problem metadata, taxonomy, publication state, and the current test-package checksum.
- Object storage owns test-package bytes. A package contains a canonical manifest and the raw input/expected-output files. The manifest is the source of truth for group order, case order, visibility, and stop-on-failure behavior.
- The package SHA-256 is calculated over the complete canonical package bytes. The key is derived from that checksum and tenant scope. Objects are immutable; uploading the same package is idempotent.
- Problem edits update current state and use the existing optimistic `version` field. There is no general Problem or taxonomy revision history.
- A judge specification pins the package checksum and the problem/runtimes/limits/reward values used for that submission. These execution snapshots are required for retry/replay and are not editable-history tables.
- A contest snapshot pins the same executable inputs when a contest is published. Problem edits cannot change the package already selected by an active contest.
- Hidden case bytes and expected outputs never appear in public responses, logs, or traces. Public sample projection exposes only sample input/output.
- Workers fetch the package by checksum, verify it, and reuse it from a bounded local disk cache. Cache misses may download again; the cache is disposable. Worker execution never trusts a mutable Problem pointer after intake.
- Old package objects are eligible for garbage collection only after no current Problem, active Contest, or retained JudgeSpec references them. Deletion is an operator/background maintenance concern, not part of a request transaction.

## Package format

The package is a deterministic ZIP archive with a fixed entry order and normalized metadata:

```text
manifest.json
cases/000000/input
cases/000000/expected
cases/000001/input
cases/000001/expected
...
```

The manifest records a format version, ordered groups, ordered cases, `sample`/`hidden` visibility, stop-on-failure policy, byte lengths, and SHA-256 for each file. ZIP entries use fixed timestamps and permissions so identical authored content produces identical package bytes and checksum. Test files are stored without lossy transformations.

## Write flow

1. The authoring request validates the manifest and bounded case payloads.
2. The service builds the deterministic package and calculates its SHA-256.
3. It uploads the object with create-if-absent semantics and verifies the resulting object identity.
4. In a PostgreSQL transaction, it checks the expected Problem version, updates current metadata/package checksum, and appends audit/outbox records.
5. If the transaction fails, the old Problem remains authoritative. The newly uploaded object is an unreferenced orphan and can be collected later.

The object is written before the database pointer so PostgreSQL never points at a package that was not uploaded. Publishing a problem changes its lifecycle; it does not create an immutable ProblemRevision row.

## Read and judge flow

1. Submission intake reads the current Problem (or the Contest snapshot) and copies the package checksum and all execution-critical settings into the durable JudgeSpec in the same transaction that accepts the submission and writes the outbox event.
2. The worker claims the job, reads the JudgeSpec, and downloads the package by its pinned checksum only on a local cache miss.
3. The worker verifies the package checksum, manifest bounds, file paths, per-file checksums, and sizes before execution.
4. It runs cases in manifest order. Expected output remains in the worker trust boundary and is not sent to the sandbox unless the checker contract specifically requires it.
5. Result rows identify the pinned package checksum and case/group positions; they do not require testcase-revision foreign keys.

## Data model changes

- `Problem`: direct current fields for title, statement, difficulty, limits, checker/runtime selection, lifecycle, counters, and nullable `test_package_sha256` until a valid package is supplied. Keep tenant, slug, author, timestamps, soft delete, and optimistic version.
- Taxonomy: direct current `Difficulty`, `Element`, and `Tag` rows. Use direct many-to-many mapping tables for Problem↔Tag, Tag↔Element, and any current reward mapping that remains part of the domain. Remove taxonomy history tables and revision-number foreign keys.
- Remove testcase payload/snapshot tables (`TestCase`, `TestcaseRevision`, `TestcaseGroup`, `TestsetRevision`, `TestAsset`). The package manifest replaces their metadata and PostgreSQL no longer stores testcase bytes.
- Remove the `ProblemRevision`, `TestsetRevision`, and testcase-history tables. Keep one current draft snapshot and one published snapshot on the `Problem` aggregate, plus the immutable execution snapshot copied into `JudgeSpec` and `ContestProblem`. These are current/execution state, not an edit-history log.
- Keep opaque snapshot IDs only inside the backend where render-artifact ownership and exact contest/submission identity require them. They do not point to history rows; the package checksum is the testcase content identity.
- Material keeps its own authoring lifecycle. Where it depends on `DifficultyRevision`, change that dependency to the current `Difficulty` identity; do not redesign Material revisioning in this work.
- Profile, onboarding, rating, and progression schemas are out of scope except for compile/schema references that must be updated because a removed Problem/Tetcase revision table was referenced.

## API behavior

- Keep the existing authoring capability and authorization boundaries.
- Save and publish are fenced by `ProblemID` plus `expected_version`. The authoring HTTP API does not expose snapshot IDs; the backend resolves the current draft selection under the Problem row lock.
- Admin authoring may read/write hidden cases. Public testcase/sample endpoints return only manifest-selected public samples.
- Worker-only package retrieval is authenticated and checksum-addressed. It returns the immutable package bytes, not a mutable “latest” alias.
- Keep public Problem response compatibility where practical; remove fields that only exposed revision identities. API routes and frontend types are updated together where a revision ID was part of the authoring contract.

## Storage and cache behavior

- Define a narrow object-store port in the Problem/application boundary and an S3-compatible adapter in infrastructure. Bucket, endpoint, credentials, TLS, and package size limits are injected from configuration.
- Use content-addressed keys scoped by tenant. Do not put raw problem slugs or case content in object keys.
- Worker cache entries are named by checksum, written to a temporary file, verified, then atomically renamed. Enforce a configured byte limit and safe concurrent download deduplication. A corrupt entry is removed and fetched again.
- Cache contents are disposable and never determine correctness. Object storage remains the durable source of test bytes.

## Schema lifecycle

Judgify's development database is intentionally recreated during this refactor. Keep the checked-in migration chain and apply one explicit cleanup migration that adds the package checksum/count and drops the discarded Problem/testcase/taxonomy history tables. Recreate the local database before using the new schema; the cleanup migration does not copy old testcase bytes into object storage. Do not silently run schema creation from the API process.

## Acceptance criteria

- A Problem can be created, edited, and published without creating Problem, taxonomy, or testcase history rows.
- Test bytes exist only in the object package, not in PostgreSQL.
- A failed database transaction cannot change the active Problem package pointer.
- A submission retry uses the same pinned package checksum even after the Problem is edited.
- Contest judging uses its published package checksum after the source Problem changes.
- Public reads never return hidden test data.
- A worker rejects a checksum mismatch, unsafe archive path, oversized package, or invalid manifest before starting a sandbox.
- The generated Ent schema and initial migration match the new model, and API, worker, and website contracts build together.
