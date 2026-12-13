# Problem and Test Package Implementation Plan

## Scope

Simplify Problem and taxonomy authoring; move testcase payloads/manifest to immutable content-addressed object storage; preserve per-submission and per-contest execution snapshots; update worker and authoring contracts. Keep profile/onboarding/rating/progression behavior unchanged. Keep Material's lifecycle unchanged and only remove references to deleted Difficulty revision data.

## Tasks

1. **Define domain/package contract**
   - Add canonical manifest and archive format with strict bounds, safe paths, deterministic ZIP metadata, checksum verification, and public-sample projection.
   - Replace testcase/revision domain types with current Problem data plus package identity.
2. **Simplify Ent schemas**
   - Make Problem own current authoring fields and package checksum.
   - Remove Problem/taxonomy/testcase revision schemas and replace direct mappings/foreign keys.
   - Keep execution snapshots on JudgeSpec/Judgement/ContestProblem as needed; pin package checksum.
3. **Add object storage and worker cache**
   - Add S3-compatible storage adapter and injected config.
   - Add bounded checksum-keyed disk cache with atomic install and checksum verification.
   - Compose the adapter into API and judge-worker roles.
4. **Refactor authoring and publication**
   - Upload immutable package first, then update Problem current state, audit, and outbox atomically.
   - Fence authoring writes with Problem ID and optimistic version; resolve the current draft snapshot on the backend instead of requiring revision IDs from the client.
   - Preserve public-only sample projection and worker-only package retrieval.
5. **Pin and execute packages**
   - Pin package checksum and problem execution data during submission intake.
   - Resolve contest submissions against the contest snapshot.
   - Load and validate the package before running testcases; persist result identity by checksum and manifest positions.
6. **Update dependent consumers**
   - Keep the authoring testcase payload contract stable while moving its persistence behind the package store; update taxonomy snapshot fields to `version` in contest contracts, Material's Difficulty reference, and queries affected by removed history entities.
7. **Apply the fresh-database schema cleanup**
   - Regenerate Ent code from the simplified schemas.
   - Keep the checked-in migration chain and add one cleanup migration that adds the package checksum/count and drops discarded Problem, testcase, and taxonomy history tables. The local database is recreated for this refactor; old testcase bytes are not migrated into object storage.
   - Remove obsolete schema/revision queries while preserving unrelated dirty changes.
8. **Review and verify**
   - Inspect the full diff for leftover Problem/Testset/Taxonomy revision references and ensure no hidden bytes enter public/logging paths.
   - Format and build affected Go packages and frontend types. Run tests only if explicitly requested.

## Completion notes

- Do not commit or push.
- Do not reset, stash, or discard existing workspace changes.
- If a current contest/submission behavior requires an execution snapshot, retain that snapshot in the owning execution record; do not recreate generic edit-history tables under another name.
