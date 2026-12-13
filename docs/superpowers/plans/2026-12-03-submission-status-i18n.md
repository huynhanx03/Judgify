# Submission, status, and catalog i18n Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace duplicated submission/judge state with submission runs and compact testcase results, while using integer status references and the existing i18n catalog consistently.

**Architecture:** Keep immutable user submissions separate from version-pinned judge runs. Store run and testcase statuses as foreign keys to the three-column status catalog; resolve translated text from `i18n_translations`. Create/update localized catalog values through transaction-bound repository operations.

**Tech Stack:** Go, Ent, PostgreSQL/Atlas, NATS JetStream, existing go-common i18n/cache, Next.js/TypeScript.

**Spec:** `docs/superpowers/specs/2026-12-03-submission-status-i18n-design.md`

## Global Constraints

- Status catalog has exactly `id`, `name`, and `description` business columns.
- Submission duplicate identity is `(user_id, idempotency_key)`; hash mismatch returns conflict.
- Every rejudge creates a run for the latest published ProblemVersion; retries reuse that run.
- No tenant column is copied into Submission or testcase result rows.
- Create may set i18n keys; update may change translation values only.
- Contest refactoring remains out of scope.
- Preserve uncommitted work already present in the checkout; do not commit.

## Review Focus

- Duplicate requests racing on the unique idempotency key must return one submission/run and create one outbox event.
- Rejudge racing with Problem publication must pin one committed latest ProblemVersion for its entire run.
- A stale worker epoch must not persist results after a new lease has been claimed.
- Missing locale values must use the existing fallback behavior without exposing an editable key.
- A deleted/renamed status key must not invalidate rows that reference its ID.

---

### Task 1: Status catalog and localized key contract

**Files:**
- Create: `api/internal/ent/schema/status.go`
- Modify: `api/internal/ent/schema/problem.go`, `material.go`, `i18n_translation.go`, `api/internal/localization/*`
- Modify: catalog domain contracts, usecases, DB repositories, and admin forms for Element, Tag, Difficulty, Level, Rank, Rarity, Trait
- Create: `api/migration/<timestamp>_status_catalog_and_localized_catalogs.sql`
- Modify: generated Ent files under `api/internal/ent/generate/`
- Modify: `website/modules/admin/catalog/*`, `website/modules/admin/dialogs/*`, catalog service/types/schemas and admin locale copy

**Interfaces:**
- Create input carries `name_key`, optional `description_key`, and localized values by configured locale; resource/domain is server-owned.
- Update input carries localized values and business-field changes; i18n keys are not accepted as mutable input.
- Translation writes execute on the caller's Ent transaction; cache invalidation runs only after commit.

- [ ] Add the three-column status schema and seed immutable keys plus localized values.
- [ ] Migrate Problem/Material status values to `status_id`; update status filters, status transitions, and status response mapping to resolve IDs by key.
- [ ] Centralize key validation and transaction-bound translation upsert for create/update.
- [ ] Apply the same localized create/update contract to existing global catalogs, preserving business identifiers such as Element/Rarity/Trait codes.
- [ ] Update admin dialogs: keys are editable on create, read-only on update; locale fields edit translation content.
- [ ] Review the generated Ent schema and migration DDL for exact table and FK shape.

### Task 2: Compact submission/run/result schema

**Files:**
- Modify: `api/internal/ent/schema/submission.go`, `judge_spec.go`, `judge_attempt.go`, `judgement.go`, `judge_test_result.go`
- Create: `api/internal/ent/schema/submission_run.go`, `submission_test_result.go`
- Modify: `api/internal/submission/domain/*`, `contract/*`, `usecase/*`, `adapters/driven/db/*`, `adapters/driver/http/*`
- Modify: `api/internal/application/workflow/submissionintake/*`, NATS consumer/outbox wiring, solve/reward projection code
- Modify: generated Ent files and the migration from Task 1

**Interfaces:**
- `Submission` owns immutable source/request identity.
- `SubmissionRun` owns `run_number`, `problem_version_id`, `runtime_profile_id`, `status_id`, `attempt_count`, `lease_epoch`, `lease_until`, lifecycle timestamps, and passed count.
- `SubmissionTestResult` owns `run_id`, one-based `test_number`, `status_id`, `time_ms`, and `memory_kb`.

- [ ] Make intake create Submission + first run + outbox event in one transaction.
- [ ] Make duplicate intake return the existing submission/run and compare `request_hash` before returning.
- [ ] Make rejudge create a new run pinned to the latest published ProblemVersion and active immutable RuntimeProfile.
- [ ] Replace per-attempt rows with run attempt count and lease fencing; ensure JetStream retry reuses the run.
- [ ] Batch-write testcase results with final run status and acknowledge NATS only after commit.
- [ ] Update submission list/detail queries and authorization so tenant scope joins through Problem and only accepted solvers can read another user's source.
- [ ] Preserve existing solve/reward idempotency and derive reward inputs from the pinned ProblemVersion.

### Task 3: Admin and API contract alignment

**Files:**
- Modify: `api/internal/problem/adapters/driver/http/*`, `api/internal/cultivation/adapters/driver/http/*`
- Modify: `website/modules/admin/catalog/*`, `website/modules/admin/dialogs/*`, `website/services/*`, `website/types/*`, `website/lib/*schema*`
- Modify: public/admin submission response mapping and status localization

- [ ] Ensure create responses and list responses translate names/descriptions using the existing locale context.
- [ ] Ensure update payloads cannot change stored i18n keys and only modify per-locale values.
- [ ] Ensure status labels use the request locale and retain numeric `status_id` as the persisted/API identity.
- [ ] Ensure public submission DTOs expose only the correct basic/result/source fields for the caller's authorization.

### Task 4: Migration and final consistency

**Files:**
- Modify: `api/migration/atlas.sum`, generated Ent schema metadata, repository SQL queries and affected DTOs

- [ ] Remove obsolete judge schema references and ensure all new FKs/indexes point to statuses, runs, and testcase results.
- [ ] Recompute Atlas migration hashes.
- [ ] Run `gofmt` on changed Go files and format the touched website files with the repository formatter.
- [ ] Inspect `git diff --check`, generated-schema consistency, and the final diff; do not stage or commit.
