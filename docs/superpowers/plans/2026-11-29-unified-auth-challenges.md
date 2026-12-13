# Unified Auth Challenges Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the separate Identity proof tables and security-email queue with `auth_challenges` plus `outbox_events`, and remove the admin account-activation invitation feature.

**Architecture:** Keep proof policy in Identity use cases and persist all short-lived auth proofs through one purpose-constrained Ent entity. Store MFA recovery-code digests beside their TOTP credential. Enqueue password-reset and recovery-contact email payloads transactionally in the existing outbox and let a specialized worker claim, send, retry, cancel, expire, and erase them. Sect and group invitations stay as web-facing application features with no email.

**Tech Stack:** Go, Ent, PostgreSQL, Atlas SQL migrations, existing Judgify outbox and lifecycle components.

**Spec:** `docs/superpowers/specs/2026-11-29-unified-auth-challenges-design.md`

## Global Constraints

- `auth_challenges.purpose` is closed to `mfa_login`, `password_reset`, and `recovery_contact_verification`; proof format remains separate.
- Preserve one-time verification, expiry checks inside transactions, five failed proofs per challenge, a five-minute email resend cooldown, and current per-purpose send quotas.
- Store MFA recovery-code digests in `credentials.credential_data`; raw recovery codes are returned once and never persisted.
- Outbox email payload is ordinary JSON for this version; clear it after success, cancellation, expiry, or terminal failure while retaining metadata.
- Remove only admin-created invited accounts and account-activation email. Sect and group invitations stay in web/application flows and do not send email.
- Fail migrations before destructive cleanup if legacy account-invited records or undrained security-email deliveries remain.
- Preserve unrelated working-tree changes; do not reset, checkout, or rewrite unrelated files.
- Do not add or run tests in this pass per the current conversation preference. Run formatting, Ent generation, and a compile build instead.

## Review Focus

- Legacy `invited` accounts or account-invitation verification state must stop the destructive migration and report counts.
- Existing reset/contact/MFA proofs must retain IDs, digests, key IDs, expiry, attempts, and one-time status during backfill.
- The same email challenge must not be accepted twice; expired or superseded challenges must not be delivered or consumed.
- Outbox delivery is at-least-once; secret payloads must be cleared on every terminal path without erasing trace metadata.
- Tenant and group invitations must remain web-only; removing account activation must not remove membership invitation routes.

---

### Task 1: Remove admin account invitation and activation

**Files:**
- Delete: `api/internal/application/workflow/userinvitation/`
- Delete: `api/internal/identity/usecase/user_invitation.go`
- Delete: `api/internal/identity/contract/user_invitation.go`
- Delete: `api/internal/identity/adapters/driver/http/user_invitation_*.go`
- Modify: `api/internal/identity/adapters/driver/http/routes.go`, `user.go`, `api/internal/infrastructure/composition/identity.go`
- Modify: `api/internal/ports/identity.go`, `api/internal/identity/contract/events.go`, `api/internal/infrastructure/eventdelivery/identity_observations.go`
- Modify: `api/internal/identity/adapters/driven/delivery/password_reset.go`, `api/internal/identity/usecase/security_email_payload.go`, `api/internal/identity/usecase/security_email_dispatcher.go`
- Remove account-invitation-only methods from `api/internal/identity/adapters/driven/db/recovery_contact.go` and their repository contracts.

**Interfaces:**
- Preserve: `tenant_invitations`, tenant invitation handlers, authenticated accept/decline flow, and all group invitation web behavior.
- Remove: admin create/resend/activate-account routes, `UserInvitationService`, account-invitation mail delivery, and account-invitation event consumers.

- [x] Remove account invitation wiring, routes, contracts, and delivery branches while keeping tenant membership invitations intact.
- [x] Remove invitation-only contact-purpose handling and account-activation token flows.
- [x] Scan source outside generated Ent and mocks for remaining account-invitation references; retain only migration/preflight references until Task 3.

### Task 2: Define the unified Ent schemas

**Files:**
- Create: `api/internal/ent/schema/auth_challenge.go`
- Modify: `api/internal/ent/schema/credential.go`, `user.go`, `user_recovery_contact.go`, `outbox_event.go`, `identity_security_constants.go`
- Delete: `api/internal/ent/schema/auth_mfa_challenge.go`, `auth_mfa_recovery_code.go`, `password_reset_token.go`, `recovery_contact_verification_token.go`, `security_email_delivery.go`
- Generate: `api/internal/ent/generate/` using the repository Ent generator.

**Interfaces:**
- `AuthChallenge` contains common lifecycle fields, MFA-only request/session fields, reset/contact identity and version fields, and optional keyed proof fields guarded by purpose-specific SQL checks.
- `Credential` stores the small list of recovery-code digest hex strings in its existing JSON data; it remains a data-only schema.
- `OutboxEvent` supports a nullable payload, payload-erasure timestamp, and `cancelled` terminal state while preserving all existing generic event metadata.

- [x] Add the unified schema, constraints, indexes, and relations; remove the four old proof/delivery entities and their edges.
- [x] Add the credential recovery-digest field to the TOTP state shape and keep models as plain data.
- [x] Regenerate Ent code from the edited schemas.

### Task 3: Add safe PostgreSQL migration and backfill

**Files:**
- Create: `api/migration/20261129000000_unified_auth_challenges.sql`
- Modify: `api/migration/atlas.sum`, `api/internal/ent/migrate/inventory/`, and desired-schema migration expectations as required by existing migration tooling.

**Interfaces:**
- Migrate old MFA, reset, and contact-verification rows into `auth_challenges`, preserving IDs, subject/version fields, digests/key IDs, expiry, attempts, and terminal state.
- Copy unused recovery-code digests into TOTP `credential_data`; used codes are not reintroduced as usable.
- Before dropping legacy account invitation state, abort if invited users or invitation-purpose account activation records remain.
- Before dropping `security_email_deliveries`, abort if ready/leased rows remain; operators drain the old worker first.
- Preserve `tenant_invitations` and any group invitation state.

- [x] Write migration SQL with explicit preflight failures and data-preserving backfills.
- [x] Update the migration inventory annotations for intentional table removals.
- [x] Update Atlas migration checksum using the repository's migration command.

### Task 4: Route Identity persistence through `auth_challenges`

**Files:**
- Modify: `api/internal/identity/adapters/driven/db/two_factor.go`, `password_reset.go`, `recovery_contact.go`, `receipt_cleanup.go`
- Modify: `api/internal/identity/domain/two_factor.go`, `password_reset.go`, and relevant port types in `api/internal/ports/identity.go`
- Modify: `api/internal/identity/usecase/two_factor.go`, `password_reset.go`, `recovery_contact.go`, `receipt_janitor.go`

**Interfaces:**
- Keep use-case-facing MFA/reset/contact operations purpose-specific; the DB adapter maps each to the common Ent `AuthChallenge` row.
- Recovery-code consume/count/delete operations update the TOTP credential JSON atomically instead of reading `auth_mfa_recovery_codes`.
- Expiry, terminal retention, resend quotas, and challenge attempt accounting operate on the unified table.

- [x] Refactor the MFA, password-reset, and recovery-contact repositories to query and mutate the common challenge table.
- [x] Move recovery-code digests into the credential update transaction and invalidate them with the TOTP credential generation.
- [x] Update cleanup results and janitor metrics to report unified challenge cleanup without referencing removed tables.

### Task 5: Send security email from the transactional outbox

**Files:**
- Modify: `api/internal/platform/eventing/event.go`, `outbox.go`, `store.go`
- Replace/refactor: `api/internal/identity/adapters/driven/db/security_email.go`
- Modify: `api/internal/identity/usecase/security_email_dispatcher.go`, `password_reset.go`, `recovery_contact.go`, `security_email_payload.go`
- Modify: `api/internal/infrastructure/composition/identity.go`, lifecycle/health wiring, and outbox event metadata validation as needed.

**Interfaces:**
- Emit closed security-email event types from the password-reset/contact-verification transaction with `aggregate_type=auth_challenge` and the challenge ID as aggregate ID.
- A specialized outbox consumer sends only current, unexpired challenges; retries reuse one event identity and remain at-least-once.
- Only security-email events may clear their payload, and only through controlled sent/cancelled/expired/terminal transitions.

- [x] Enqueue plaintext JSON email payloads in the same transaction as challenge issuance.
- [x] Claim/send/finalize outbox email events with fenced leases; cancel superseded/expired events and clear secret payloads on terminal paths.
- [x] Replace the dedicated delivery table with the outbox-backed repository and worker; retain the payload codec that validates outbox JSON.

### Task 6: Remove obsolete statuses and finish integration

**Files:**
- Modify: Identity contract/application event handlers, `api/internal/ent/schema/user.go`, `api/internal/identity/domain/session.go`, event delivery registrations, generated Ent/mock outputs, and affected docs/configuration.
- Preserve: tenant and group web invitation routes and membership behavior.

- [x] Remove the `invited` account status and account-invitation observation/event vocabulary after migration preflight is added.
- [x] Update generated mocks and remove stale source references to the deleted entities, tables, purposes, and worker.
- [x] Run `gofmt`, Ent generation, targeted Go builds, website production build, and migration inventory. Tests were not run per the current preference. Full `go build ./...` remains blocked by the untouched `internal/testutil/cache.go` call to missing `L1Engine.Close`.
- [x] Review the resulting diff to ensure pre-existing unrelated changes remain untouched and no group/tenant invitation was removed.
