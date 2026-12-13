# Identity and organization schema cleanup

## Intent

Simplify Judgify's identity and authorization data model around the decisions made during schema review. Keep user profile attributes global and direct, combine tenant/team records under organizations, preserve Casbin as the authorization evaluator, and keep each service process's authorization snapshot in RAM.

## Goals

- Make `attribute_definitions` the single current definition for each profile key and keep each user's value in one row per attribute.
- Remove attribute definition revision history and the profile schema state/fence table.
- Validate registration and profile updates against the current definitions read from PostgreSQL; reject stale schema fingerprints so the client can reload.
- Represent tenants and teams with one `organizations` table, with a team belonging to exactly one tenant.
- Use shared `organization_memberships` and `organization_invitations` tables for tenants and teams.
- Only allow a team invitation to target a user who is already an active member of the parent tenant. Accepting a team invitation never creates tenant membership.
- Store shared role definitions in `roles` with an integer `type` (`1=system`, `2=tenant`, `3=team`) and a unique `(type, key)`; organization-specific assignments and policies remain in `casbin_rules` domains.
- Keep `authorization_resources`, `authorization_actions`, and `authorization_states` as the persisted authorization catalog/revision model.
- Keep the active Casbin runtime in process RAM; PostgreSQL remains authoritative and instances reconcile using `authorization_states`. Do not add Redis.
- Keep global identity data global. Keep `tenant_id` on data that is genuinely tenant-owned and needs direct tenant filtering; do not add it to global identity rows merely because signup currently runs under the Community scope.

## Non-goals

- Do not change login, OAuth, MFA, recovery contact, challenge, receipt, or outbox behavior.
- Do not remove `user_recovery_contacts` or onboarding trait offers.
- Do not add a profile state row, distributed lock service, Redis adapter, or Redis authorization cache.
- Do not change unrelated product routes or FE views. Add only the authorization-catalog API needed to manage the persisted resource/action rows.
- Do not add team creation or invitation endpoints in this schema-cleanup slice. When those endpoints are introduced, they must require an active parent-tenant membership to invite and must add only team membership on acceptance.
- Do not make the API's route guards dynamically appear when a catalog entry is added. A catalog entry can be granted only where application code enforces that resource/action pair.

## Profile attribute model

### `attribute_definitions`

One row describes the current definition of a key. Store its key, kind, data type, label, description, visibility, validation JSON, user-editable flag, onboarding requirement, display order, status, and optimistic `version` directly in this table. Keys are globally unique. Definitions are global because onboarding and user profiles are global, not tenant-specific.

Updates replace the current definition and increment `version`. There is no draft/active pointer, definition revision table, data migration workflow, or revision ID on a value. An update that makes existing values invalid is rejected; type-changing migrations are a separate future feature if the product needs them.

### `user_attribute_values`

One row stores one current `value` for `(user_id, attribute_id)` as JSONB and a value `version` for concurrent edits. The write path validates and canonicalizes the typed scalar before persisting it. The value references the definition, not a historical definition revision. It has no `tenant_id` or duplicate text projection.

## Database dialect

Judgify's checked-in schema targets PostgreSQL. Ent JSON fields use one shared PostgreSQL `jsonb` mapping; SQLite dialect mappings and the SQLite-only test driver are removed. Ent's generated client may still contain generic dialect branches emitted by Ent itself.

### Registration and schema freshness

The schema endpoint reads active required definitions from PostgreSQL and returns a deterministic SHA-256 checksum over the returned definitions. Registration echoes the checksum and values keyed by definition ID. The use case reloads current definitions, recomputes the checksum, validates every required value against current type/validation rules, and rejects a mismatch with a conflict that instructs the client to reload. No revision counter or profile state table is required.

The server does not trust the client's field list or type rules. Profile update endpoints also load the current definition before validating a value. Admin definition writes use the definition's `version` as the optimistic concurrency precondition.

## Organization model

### `organizations`

Replace the tenant-only root table with one table containing `type` (`tenant` or `team`), name, slug, status, and rename metadata. A tenant has no parent. A team has one required parent tenant. Slugs are unique within the organization type and parent scope; tenant slugs remain globally unique. Existing tenant IDs and their fields are preserved by migration.

### Memberships and invitations

`organization_memberships` replaces `tenant_memberships` and stores organization, user, membership status, join time, and leave time. The unique identity is `(organization_id, user_id)`.

`organization_invitations` replaces `tenant_invitations` and stores organization, existing invitee user, inviter, status, expiry, and response time. It is an in-app invitation; it does not send email. A pending invitation is unique per organization and invitee.

Tenant invitation behavior stays the same. Team invitations use the same in-app table and do not send email. The team lifecycle API is outside this schema-cleanup slice; when it is added, invitation creation and acceptance must require active membership in the team’s parent tenant, and acceptance must create only team membership. Database foreign keys ensure the referenced organization and user exist; the organization service enforces parent-type and membership rules.

### Roles and Casbin

`roles` is the single shared role-definition table. Its integer `type` is `1` for system, `2` for tenant, and `3` for team. A role definition is reusable across all organizations of its type; `(type, key)` is unique. Tenant-specific grants and policies stay scoped by the organization domain in `casbin_rules`, so `roles` has no `organization_id`, `is_system`, or organization edge. Existing per-organization role definitions with the same type/key are consolidated only when their metadata agrees; migration preflight stops on conflicting metadata. `tenant_roles` remains removed.

`casbin_rules` remains the canonical role assignment and policy storage used to construct the RAM enforcer. Organization-scoped membership/role domains use the existing tenant domain for tenant scopes and an organization-specific domain for team scopes. Membership records remain the source of membership truth; Casbin grouping/policy rows remain the source of authorization assignments. No separate role-membership table is added.

### Authorization catalog and revision

`authorization_resources` and `authorization_actions` are persisted catalog rows used by the administration API. They are no longer presented as an immutable in-code catalog. Stable keys referenced by route guards remain string identifiers in application code; resource/action labels and the admin catalog are read from the database. Policy writes validate that the referenced resource/action exists and is active in the database.

`PUT /authorization/catalog` replaces the catalog at an expected authorization revision and requires an audit reason. Missing resources/actions are deactivated; their policy grants are deleted in the same transaction before the authorization revision advances. Re-activating an entry does not restore old grants. The Casbin snapshot remains in RAM and refreshes through the existing revision/outbox path.

`authorization_states` remains a single durable desired-revision row. Mutations update `casbin_rules`, catalog data (when applicable), audit/outbox data, and the desired revision in one transaction. Each service instance keeps an immutable Casbin snapshot in RAM and periodically reconciles its applied revision with PostgreSQL. Authorization checks do not query the database for the full policy on each request.

## Tenant data ownership

Keep `tenant_id` on tenant-owned domain data whose repository queries or mutations must be directly isolated by tenant (for example contests, content, submissions, judging records, and tenant-owned notifications). Remove it from global identity definitions, profile values, and global onboarding trait offers and their talents. A child row may keep the column when it is queried directly and must be tenant-filtered without relying on a join; do not remove it solely to reduce column count if that weakens isolation or hot-path query plans.

## Migration and deployment

- Add ordered forward-only SQL migrations for profile flattening, organization unification, persisted catalog seed data, and the final role/profile/onboarding cleanup; do not rewrite the existing migration chain.
- Backfill active attribute revision data into `attribute_definitions`; retain only each user's current value and remove revision foreign keys before dropping revision/state tables.
- Preserve existing tenant IDs while renaming/migrating tenant roots and membership/invitation rows into organizations.
- Map existing roles to integer types, consolidate identical organization role definitions by `(type, key)`, seed shared tenant owner/member definitions, and drop role organization ownership and the obsolete flag.
- Seed the persisted authorization catalog from the current catalog during migration so existing role policies remain valid.
- Keep the migration transactional where supported. Preflight and fail with a clear count if source rows cannot be mapped without losing live data.
- Regenerate Ent only after the schema is updated, then update tenant interceptors and all repository/use-case references.

## Trade-offs

- Current attribute definitions and values become easy to query and validate, while immutable schema history and bulk conversion workflows are removed.
- A stale registration form receives a conflict and must reload; there is no global profile lock row.
- Organization type makes tenant/team queries share one table and common membership/invitation contracts. Parent and team membership rules remain application invariants.
- The database catalog is editable and useful to admin UI, but an entry cannot add behavior without a matching application route/guard.
- Casbin evaluation stays fast in RAM. Cross-instance updates converge through the durable authorization revision and reconciler rather than a shared cache.
- Tenant IDs remain duplicated on some tenant-owned child records to keep tenant isolation explicit and efficient.
- Role metadata becomes shared by type; organization-specific permissions remain isolated by Casbin domain. Conflicting metadata for the same type/key blocks migration for reconciliation.
- Onboarding offers are global rows and no longer require tenant context; authentication challenge behavior stays unchanged.
