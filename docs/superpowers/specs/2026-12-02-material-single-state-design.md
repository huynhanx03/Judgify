# Material Single-State Design

## Intent

Make Material follow the simpler Problem model: one current row, an immutable version history, shared global taxonomy, and a separate statistics row. Remove editorial workflow and identity tables that are not needed by the product.

## Decisions

- Address materials by UUID. Remove canonical slugs and use `/materials/:id` for public detail and related-content routes.
- A Material stores one current state. `status` is numeric: `0 = published`, `1 = archived`. The browser may hold unsaved edits; a complete Save persists and publishes the new state immediately. Archive and restore are explicit transitions. Remove persisted draft and review states.
- `Material.version` is the optimistic concurrency token. Each content or status change checks the expected version and appends an immutable `MaterialVersion`. Rollback copies the selected version into the current row as `current_version + 1`, preserving the current status.
- Keep `visibility` (`public` or `authenticated`) because it controls who may read a published material. It is separate from publication status.
- Keep `difficulty_id` and use the existing global Difficulty catalog.
- Remove `MaterialCategory`; use the existing global Tag catalog for filtering. Problem and Material link to the same Tags. Tag-to-Element relations remain global; Material does not get a separate Element or tag-mapping table.
- The current Material-to-Tag relation stays a normal Ent many-to-many edge. `MaterialVersion.snapshot` stores the selected Tag IDs for history and rollback. Remove `MaterialRevisionTag`, which stores tag links separately for each old revision.
- `MaterialVersion` is append-only and stores `id`, `material_id`, `version`, canonical JSON snapshot, snapshot checksum, `created_by`, and `created_at`. The snapshot includes title, description, body, difficulty, visibility, estimated reading time, selected Tag IDs, and rendered-artifact identity.
- `MaterialStats` stores `view_count` separately from the frequently read Material row. Keep `MaterialViewDaily` as a viewer/day deduplication receipt and its outbox projection marker so this refactor does not change unique-view semantics. The view projection updates `MaterialStats`, not `Material`.
- The Material row contains only the current authoring/public projection, tenant ownership, status/version, and current render-artifact pointer. Remove soft delete; archive is the reversible visibility state.
- `tenant_id` remains on tenant-owned Material rows. Difficulty, Tag, Element, and their admin-managed catalog entries remain global. Version and statistics ownership is resolved through `material_id`.
- Remove MaterialCategory and MaterialSlug endpoints, services, permissions, FE pages/forms, and response fields. Replace revision naming with version naming for Material content history.
- Keep rendering sanitization, authorization, audit/outbox records, tenant isolation, cursor filtering, and daily view deduplication behavior.

## Current Material Fields

Keep the common UUID, tenant, timestamps, and optimistic `version` fields, plus:

| Field | Purpose |
| --- | --- |
| `author_id` | Author/editor attribution |
| `title`, `description`, `content` | Current learning material |
| `difficulty_id` | Shared global difficulty |
| `status` | Published or archived |
| `visibility` | Public or authenticated-reader access |
| `estimated_read_minutes` | Reading-time projection computed on Save |
| `render_artifact_id` | Sanitized rendering for current content |

The current Tag relation is normalized through Ent's many-to-many edge. View totals are read from `MaterialStats`, not copied into the content row.

## Behavior

1. Create an archived shell with a stable UUID. The first complete Save validates content, renders/sanitizes Markdown, writes the current Material row and immutable version in one database transaction, and publishes it. A failed Save leaves the shell archived.
2. Save and status transitions use expected-version checks. They append an immutable snapshot and corresponding audit/outbox records transactionally.
3. Rollback reads a selected `MaterialVersion`, restores its content, taxonomy IDs, and render artifact into the current row, increments the current version, and preserves status and visibility rules as specified by the command.
4. Public routes use UUIDs. Archived material is never returned to public readers. Visibility remains enforced for published material.
5. A detail view records one privacy-preserving viewer receipt per material and UTC day. The outbox projection increments `MaterialStats.view_count` exactly once; reconciliation can repair a missed projection.

## Removed Structures

- `MaterialCategory` and `material_categories`
- `MaterialSlug` and `material_slugs`
- `MaterialRevisionTag` and `material_revision_tags`
- Current-row duplicate draft/published revision and render-source pointer families
- Material soft-delete columns and draft/review lifecycle states
- Direct `Material.view_count`; aggregate count moves to `MaterialStats`

`MaterialViewDaily` remains because it is an idempotency ledger for unique daily views, not an aggregate stats table.

## Constraints and Non-Goals

- This is a clean-database schema workflow; no historical Material data backfill or compatibility adapter is required.
- Do not add a new taxonomy just for Material. Tags, Difficulty, and Elements stay shared and globally managed.
- Do not put business transitions in Ent schema/model structs.
- No commit or push.

