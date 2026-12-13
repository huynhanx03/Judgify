# Identity and organization schema cleanup plan

> **For agentic workers:** implement this plan in order. Preserve unrelated working-tree changes.

**Goal:** Apply the simplified profile, organization, role, and authorization catalog model agreed in the schema review.

**Architecture:** Global profile definitions live directly in `attribute_definitions`; each profile value points only to its user and definition. Tenants and teams share `organizations`, `organization_memberships`, and `organization_invitations`. `roles`, `casbin_rules`, and `authorization_states` remain the role/policy/revision backbone. Each process evaluates with a RAM Casbin snapshot and reconciles against PostgreSQL.

**Tech Stack:** Go, Ent, PostgreSQL, Atlas SQL migration chain, Casbin.

**Spec:** `docs/superpowers/specs/2026-11-29-identity-schema-cleanup-design.md`

## Global constraints

- Do not rewrite any already checked-in migration; create a forward migration and preserve existing data.
- Do not drop `user_recovery_contacts`, onboarding offers, `authorization_states`, `casbin_rules`, or the RAM authorization runtime. Remove tenant ownership from global onboarding offer rows only.
- Keep `auth_challenges` unchanged.
- Store only `canonical_value` on profile values; remove the duplicate text projection and its legacy conversion helper.
- Store role type as integer `1=system`, `2=tenant`, `3=team`; role definitions are shared by type and key, without `organization_id` or `is_system`.
- Do not introduce Redis, a distributed cache, a team-to-tenant auto-join, invitation emails, or a role-membership table.
- Preserve stable permission key constants used by route guards, while moving catalog presentation and validation to PostgreSQL.
- Do not put business rules on Ent models or DTOs.
- Do not add or run tests unless the user asks. Use formatting, generation, migration/schema validation, and diff inspection only.
- Keep all existing uncommitted user changes and avoid broad cleanup/reset operations.

## Review focus

- Existing tenant IDs, tenant names/slugs/status, memberships, invitations, policy rules, and active profile values survive migration.
- Profile registration rejects stale schema checksums and validates against the current database definition; no request trusts a client-supplied definition revision.
- Two definitions cannot share a key; two active values cannot exist for one user/definition.
- Teams always have one tenant parent; team invites require an active parent-tenant membership and acceptance creates no tenant membership.
- Role definitions are unique by `(type, key)`; Casbin organization domains continue to isolate organization-specific grants.
- Dynamic catalog policy validation accepts only persisted active resource/action pairs; route guards still enforce their explicit stable keys.
- Authorization reads use in-memory Casbin snapshots and reconciliation; no Redis or per-request full policy read is added.
- Tenant isolation remains enforced on genuinely tenant-owned data.

---

### Task 1: Flatten profile attribute definitions and remove profile fences

**Files:**
- Modify: `api/internal/ent/schema/attribute_definition.go`
- Modify: `api/internal/ent/schema/user_attribute_value.go`
- Remove: `api/internal/ent/schema/attribute_definition_revision.go`
- Remove: `api/internal/ent/schema/profile_schema_state.go`
- Modify: `api/internal/identity/domain/attribute_definition.go`, `attribute_revision.go`, and `user_attribute_value.go`
- Modify: profile schema/attribute ports, repositories, use cases, DTOs, handlers, registration, profile reads, and migration inventory that reference revisions/fences
- Create: a forward SQL migration that copies active definition metadata and current values, then drops obsolete revision/state structures
- Regenerate: `api/internal/ent/generate/**`

- [x] Move current definition fields into `attribute_definitions`, remove tenant ownership, and keep a version column for optimistic updates.
- [x] Make values unique by `(user_id, attribute_id)`, remove tenant/revision/provenance columns and edges, and preserve canonical typed values.
- [x] Replace revision/fence evidence with a current-schema checksum and definition IDs; validate using definitions read from PostgreSQL.
- [x] Remove draft/publish/archive-preview and bulk revision-conversion flows; retain direct create/update/archive operations with current-value validation.
- [x] Remove stale generated and runtime references to revision/state records.
- [x] Add the forward data migration with explicit preflight checks for definitions or values that cannot be mapped without ambiguity.

### Task 2: Persist and use the authorization catalog

**Files:**
- Modify: `api/internal/identity/contract/authorization.go`
- Modify: `api/internal/ports/identity.go`
- Modify: `api/internal/identity/adapters/driven/db/authorization_policy.go`
- Modify: `api/internal/identity/usecase/authorization.go`, `authorization_validation.go`, and authorization HTTP adapters/routes
- Modify: `api/internal/ent/schema/authorization_resource.go`, `authorization_action.go`, and generated Ent code if fields/indexes need status/scope metadata
- Modify: authorization seed/bootstrap and migration SQL
- Modify: `api/pkg/permissions/catalog.go` and call sites only as required; retain stable key/action constants for route guards

- [x] Add repository reads and mutations for resource/action catalog rows and expose database-backed catalog results to the API.
- [x] Validate ordinary policy rules against active persisted catalog rows, preserving the protected superadmin wildcard rule.
- [x] Seed all current resource/action labels and descriptions before switching reads, so existing policies remain resolvable.
- [x] Keep `authorization_states` transactional and keep the Casbin runtime/reconciler in RAM.
- [x] Remove static catalog lists and `Contains` validation only after all runtime catalog lookups are wired.

### Task 3: Unify tenant and team storage

**Files:**
- Create: `api/internal/ent/schema/organization.go`, `organization_membership.go`, and `organization_invitation.go`
- Modify: `api/internal/ent/schema/role.go` and `user.go`
- Remove after cutover: `tenant.go`, `tenant_membership.go`, `tenant_invitation.go`, and `tenant_role.go`
- Modify: `api/internal/tenant/**`, tenant scope middleware, bootstrap/community initialization, worker tenant listing, audit/outbox organization edges, and relevant composition code
- Create: forward SQL migration that renames/backfills tenant rows and migrates tenant roles
- Regenerate: `api/internal/ent/generate/**`

- [x] Add organization type (`tenant`/`team`) and parent rules; keep current tenant API behavior on organization rows of type tenant.
- [x] Move existing membership and in-app tenant invitation operations to organization IDs and keep the existing-user-only invitation contract.
- [ ] Add team creation/invitation endpoints. Team invitations must require active membership in the parent tenant, and acceptance must create only team membership. These endpoints do not exist in the current API surface and are deferred as a separate product slice.
- [x] Merge tenant role definitions into `roles`; keep policy and user-role assignments in Casbin.
- [x] Migrate tenant rows with the same IDs and migrate membership/invitation/role records before dropping old tables.
- [x] Update every non-generated runtime reference to old Ent tenant entities.

**Ruling:** Defer team lifecycle endpoints to a separate product slice — the repository has no team service/routes, and authorization scope loading currently accepts only system and tenant domains — team creation and invitations remain unavailable until that follow-up, while the shared schema and active-parent-membership rule are ready for it.

### Task 4: Audit tenant ownership and finish schema cutover

**Files:**
- Modify: `api/internal/ent/tenant_isolation.go` and tenant-owned schema mixins only where the spec changes ownership
- Modify: `api/internal/ent/schemaextras/**`, migration inventory/verification data, schema documentation, and forward migration checksum
- Regenerate: `api/internal/ent/generate/**`

- [x] Remove tenant ownership from global profile definitions/values and verify registration no longer depends on Community tenant scope for profile data.
- [x] Keep tenant filters on domain tables that require direct scoped reads; remove only proven duplicate/global ownership fields.
- [x] Refresh Ent schema generation and migration inventory/checksum without reverting pre-existing generated changes.
- [x] Inspect migration ordering and preflight behavior, search for stale old table/type references, format changed Go files, and review the complete diff.

## Completion criteria

- The new Ent schema matches the forward migration's table/field/index shape.
- Runtime code no longer references attribute revisions/profile state or legacy tenant Ent entities.
- Existing tenant and authorization data have a deterministic migration path with no silent deletion of live rows.
- The API catalog is PostgreSQL-backed and revision-fenced; catalog updates invalidate grants when entries are deactivated, and the Casbin runtime remains process-local RAM.
- Team storage is ready, but team create/invitation API behavior remains a separate implementation slice; no current route can create team invitations.
- Tests are not run per the user's standing instruction; report that clearly and list any remaining verification limits.

## Verification recorded

- `atlas migrate validate --dir file://migration` — passed.
- `git diff --check` — passed.
- `go build ./internal/identity/... ./internal/tenant/... ./internal/ent/... ./internal/infrastructure/authz/... ./internal/infrastructure/composition/...` — passed.
- Full API `go build ./...` — passed after the local go-common checkout added the JetStream transport and the worker switched from Forge.
- Tests — not run per the user's standing instruction.

---

### Task 5: Finish role, onboarding, and profile-value simplification

**Files:**
- Modify: Ent schemas for roles, organizations, onboarding offers, and profile values
- Modify: role repositories, domain/contract/HTTP mappings, bootstrap-admin, tenant bootstrap, authorization role lookup, and role admin client types
- Modify: `api/internal/ent/tenant_isolation.go` to stop treating global onboarding offers as tenant-owned
- Modify: profile value persistence/read mapping and remove `LegacyProjection`
- Create: a forward migration that safely consolidates identical roles, removes role organization ownership and duplicate profile text, and removes onboarding tenant columns/indexes
- Regenerate: `api/internal/ent/generate/**`

**Interfaces:**
- Role type values are `1=system`, `2=tenant`, `3=team`; existing role CRUD remains system-role CRUD, while tenant/team definitions are shared.
- User profile storage uses canonical JSON as the only stored value; fixed response fields are projected directly without a second database value.
- `auth_challenges` and its schema are untouched.

- [x] Update the role Ent/domain/API model and all consumers to use integer `type`; remove role organization relations and per-organization role creation.
- [x] Remove the legacy text projection and all `LegacyProjection` persistence/read dependencies; retain one typed JSON value.
- [x] Remove tenant ownership/indexes from both global onboarding offer tables and from the tenant isolation list.
- [x] Add the forward migration with role conflict preflight and destructive-operation annotations.
- [x] Regenerate Ent, update Atlas migration checksums, and inspect stale references and the final diff.

### Task 6: Make the Ent schema PostgreSQL-only and simplify profile value naming

- [x] Replace repeated JSON dialect maps with one PostgreSQL JSONB schema helper; remove SQLite mappings from all Ent schemas.
- [x] Rename the persisted profile JSON column and Ent/domain field to `value`; retain canonicalization in the write path.
- [x] Move the SQLite-backed capability persistence tests to the PostgreSQL integration harness and remove the SQLite driver dependency.
- [x] Regenerate Ent, add the forward column rename migration, update checksums, and inspect the complete schema source for stale SQLite mappings.
- [x] Build the API and validate migrations; do not run tests per the standing instruction.

**Task 6 verification:** `go build ./...`, compile-only `go test -c` for the capability DB package, `atlas migrate validate`, and `git diff --check` passed. No tests were executed.
