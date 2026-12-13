# Problem Single-State Implementation Plan

**Spec:** `docs/superpowers/specs/2026-12-01-problem-single-state-design.md`

## Scope

Replace Problem draft/published revision selections with one current state, immutable `ProblemVersion` history, `ProblemStats`, actual taxonomy relations, object-storage testcase package references, and version-owned render artifacts. Update API, submission/contest snapshots, and the website authoring flow to the same contract.

## Steps

1. **Define the domain contract**
   - Add the closed numeric Problem status values and transition rules.
   - Define a complete immutable ProblemVersion snapshot and rollback operation.
   - Remove synthetic mapping identity from reward snapshots/checksums; identify taxonomy entries by their actual IDs and frozen facts.
   - Remove slug and separate draft/publication lifecycle concepts from Problem commands and projections.

2. **Reshape the Ent schema**
   - Reduce `Problem` to current data, status, optimistic version, and current render/package pointers.
   - Add append-only `ProblemVersion` with unique `(problem_id, version)` and complete snapshot/checksum.
   - Add `ProblemStats` keyed only by `problem_id`.
   - Point render sources at a ProblemVersion and remove mapping identity fields/indexes/checks.
   - Remove Problem soft-delete and duplicate publication/counter/snapshot fields.

3. **Refactor Problem persistence and use cases**
   - Replace draft-save/publish with one atomic save that immediately updates current state. The browser may keep unsaved editor state; persisted content is always a published or archived ProblemVersion.
   - Keep the private create shell, full save, archive, restore, and rollback version-fenced; save/status/rollback operations transactionally append history, audit, and outbox records.
   - Read the authoring projection from current Problem plus its package and render artifact.
   - Update public/admin reads and list filters to use ID and numeric status.

4. **Refactor reward and judge snapshots**
   - Freeze real taxonomy IDs and reward facts in ProblemVersion/JudgeSpec without fake mapping IDs.
   - Pin package SHA-256/count in each saved version and JudgeSpec.
   - Rename Problem revision identities to version identities across submission, contest snapshot, cultivation reward provenance, and outbox contracts where they refer to Problem content.
   - Keep older submissions/contest snapshots immutable and independent from current Problem edits.

5. **Move counters off Problem**
   - Create/read/update `ProblemStats` from submission intake/finalization.
   - Keep counter writes out of Problem's content version and updated timestamp.
   - Return counts in public/admin projections through the stats read path.

6. **Update HTTP and website contracts**
   - Replace draft/publish routes and commands with save, archive/restore, and rollback-by-version.
   - Remove slug form fields and slug paths; use Problem UUID.
   - Update create/edit forms, response types, contest projections, and authoring catalog policy.

7. **Generate and migrate schema**
   - Regenerate Ent from the schema source.
   - Add a migration for the clean database schema: drop obsolete Problem draft/published and mapping columns, create `problem_versions` and `problem_stats`, and update render/submission/contest identity columns and constraints.
   - Refresh the migration checksum using the repository's Atlas workflow.

8. **Review and verify**
   - [x] Search runtime code for stale Problem slug, draft/publish selection, synthetic mapping IDs, and Problem revision identities.
   - [x] Keep submission counters in `ProblemStats`, outside Problem aggregate writes.
   - [x] Format changed Go files and compile the API.
   - [x] Typecheck the website.
   - [x] Inspect the migration checksum and avoid modifying unrelated working-tree files.
   - Tests were not run in this implementation pass.

## Completion

The clean schema, API contracts, persistence, version/status transitions, submission and contest snapshots, and admin authoring flow now use the single-current-state design. No commit or push was created.

## Execution Notes

- Existing checkout contains unrelated uncommitted changes. Do not reset or clean the worktree.
- The existing migration chain drops legacy testcase tables; the final schema must use the object package checksum instead of depending on those tables.
- Keep schemas as plain data definitions. Business transitions and rollback logic belong to the use case/repository.
- No commit or push.
