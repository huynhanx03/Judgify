# Material Single-State Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Refactor Material to one current state plus immutable history, shared global Tag/Difficulty, ID-based routes, and separately stored view statistics.

**Architecture:** The Material row is the read/write current projection. MaterialVersion is the append-only rollback source. Current Tag membership uses the existing Ent relation and version snapshots retain Tag IDs. MaterialStats holds aggregate views while MaterialViewDaily remains the dedupe receipt.

**Tech Stack:** Go, Ent, PostgreSQL, Gin, React/TypeScript, existing content-render, audit/outbox, and tenant infrastructure.

**Spec:** `docs/superpowers/specs/2026-12-02-material-single-state-design.md`

## Global Constraints

- Material status is `0 = published`, `1 = archived`.
- Tag, Difficulty, and Element catalogs are global; Material rows remain tenant-owned.
- Content mutations use optimistic `version` checks and append one immutable MaterialVersion.
- Daily view deduplication remains one receipt per viewer/material/UTC day; the aggregate writes to MaterialStats.
- No compatibility path or backfill for legacy Material data is required.
- Do not commit or push.

## Review Focus

- Stale Material version conflicts must not overwrite current content; exercise in the existing authoring use case coverage.
- Archived or authenticated-only content must remain hidden from public routes; exercise in handler/repository behavior.
- Rollback must create a new increasing version and preserve current publication state; exercise in lifecycle behavior.
- Duplicate daily view receipts must not increment stats twice; exercise in view projection behavior.
- Cross-tenant access must remain isolated while shared taxonomy remains readable; exercise in existing authorization/tenant behavior.

---

### Task 1: Define the Material schema and domain contract

**Files:**
- Modify: `api/internal/ent/schema/material.go`
- Create: `api/internal/ent/schema/material_version.go`
- Create: `api/internal/ent/schema/material_stats.go`
- Remove: `api/internal/ent/schema/material_category.go`
- Remove: `api/internal/ent/schema/material_revision.go`
- Remove: `api/internal/ent/schema/material_slug.go`
- Remove: `api/internal/ent/schema/material_tag.go`
- Modify: `api/internal/material/domain/material.go`
- Create: `api/internal/material/domain/material_version.go`
- Remove: `api/internal/material/domain/material_category.go`
- Remove: `api/internal/material/domain/revision.go`
- Modify: `api/internal/material/contract/material.go`
- Remove: `api/internal/material/contract/material_category.go`

- [ ] Add current Material fields/status, immutable version snapshot contract, MaterialStats, and remove Category/Slug/revision-selection types.
- [ ] Keep global Difficulty and Tag IDs; version snapshots contain Tag IDs and current Tag relations remain normalized.

### Task 2: Refactor persistence and use cases

**Files:**
- Modify: `api/internal/ports/material.go`
- Modify: `api/internal/material/adapters/driven/db/material.go`
- Modify: `api/internal/material/adapters/driven/db/material_builder.go`
- Replace: `api/internal/material/adapters/driven/db/production.go`
- Remove: `api/internal/material/adapters/driven/db/material_category.go`
- Remove: `api/internal/material/adapters/driven/db/material_category_builder.go`
- Modify: `api/internal/material/usecase/material.go`
- Replace: `api/internal/material/usecase/production.go`
- Modify: `api/internal/material/usecase/view.go`
- Modify: `api/internal/infrastructure/eventdelivery/routes.go`

- [ ] Implement create-shell, full Save, archive, restore, and rollback by MaterialVersion with expected-version checks.
- [ ] Store current Tag relations and snapshot IDs in the same transaction as MaterialVersion and audit/outbox.
- [ ] Move view-count projections from `materials.view_count` to `material_stats.view_count`; retain daily receipt deduplication.
- [ ] Remove direct read-side view increments so only the deduplicated view event updates stats.

### Task 3: Update HTTP and application wiring

**Files:**
- Modify: `api/internal/material/adapters/driver/http/routes.go`
- Modify: `api/internal/material/adapters/driver/http/material.go`
- Modify: material request/response DTO and mapper files under `api/internal/material/adapters/driver/http/`
- Modify: `api/internal/infrastructure/composition/material.go`
- Modify: `api/internal/ent/schema/user.go`
- Modify: `api/internal/ent/schema/difficulty.go`
- Modify: `api/internal/ent/schema/tag.go`
- Modify: `api/internal/ent/migrate/inventory/inventory.go`
- Modify: `api/internal/ent/desiredschema/schema.go`

- [ ] Replace slug lookup with UUID detail/related routes; remove category and slug endpoints/services.
- [ ] Expose concise Save/archive/restore/rollback and version-history endpoints.
- [ ] Update composition, Ent edges, inventory, and desired-schema references.

### Task 4: Update website and API contracts

**Files:**
- Modify: material API constants, service, and types under `website/constants/api/`, `website/services/`, and `website/types/`
- Modify: material editor, detail, list, filter, and history components under `website/modules/`
- Remove: category management page/dialog and slug/lifecycle-only UI
- Modify: website i18n catalogs

- [ ] Use material UUID routes and fields from the new API contract.
- [ ] Replace category filters with shared Tag filters and keep shared Difficulty filters.
- [ ] Show version history and rollback while editing current content; remove draft/review/slug controls.

### Task 5: Regenerate Ent and add migration

**Files:**
- Regenerate: `api/internal/ent/generate/`
- Create: migration removing legacy category/slug/revision-tag tables and Material columns, adding MaterialVersion and MaterialStats.
- Modify: `api/migration/atlas.sum`

- [ ] Generate Ent from schema source and create the Atlas migration for the clean database chain.
- [ ] Preserve shared Tag/Difficulty tables and MaterialViewDaily receipts; no legacy data backfill.

### Task 6: Verify the refactor

- [ ] Run `gofmt` on changed Go files.
- [ ] Run `go build ./...` in `api`.
- [ ] Run `npm run typecheck` in `website`.
- [ ] Run `git diff --check` and search for stale Material category, slug, draft/review, revision, and `view_count` references.
- Tests are not part of this pass unless requested.

## Execution Notes

- The checkout contains unrelated uncommitted work; preserve it.
- Do not commit or push.
