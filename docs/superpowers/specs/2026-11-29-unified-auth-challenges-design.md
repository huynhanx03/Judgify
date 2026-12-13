# Unified auth challenges and email outbox

**Status: Approved for implementation.** No implementation changes are included in this document.

This draft supersedes the storage and email-delivery portions of [`2026-11-24-totp-two-factor-design.md`](2026-11-24-totp-two-factor-design.md); the TOTP setup and login behavior remains in scope as described there unless this draft changes it.

## Intent

Simplify Judgify Identity by representing short-lived authentication proofs in one `auth_challenges` table, storing MFA recovery-code digests with their TOTP credential, and delivering security email through the existing `outbox_events` table. Keep authentication proof state separate from application membership invitations.

Remove the Identity flow that lets an administrator create an `invited` account and email an activation link. In-app invitations from a sect/tenant or group are application features shown in the web UI; they do not send email and do not belong in `auth_challenges`.

## Goals

- Replace `auth_mfa_challenges`, `password_reset_tokens`, and `recovery_contact_verification_tokens` with one explicit relational table.
- Use a closed `purpose` enum for the business action and a separate proof method/format for how the user proves it.
- Keep TOTP seed ciphertext and recovery-code digests in `credentials.credential_data`; remove `auth_mfa_recovery_codes`.
- Enqueue password-reset and recovery-contact emails in `outbox_events` in the same transaction as the corresponding challenge.
- Store email payload as ordinary JSON for now. Clear its secret-bearing payload after successful delivery, cancellation, or expiry while retaining outbox metadata.
- Remove Identity admin-created account invitations and their email activation flow.
- Keep sect/group invitations as web-facing application workflows; they do not send email. Keep `tenant_invitations` for the current tenant/sect flow.

## Non-goals

- Implement or reshape sect/group invitation workflows in this auth refactor. They remain web-facing application features and do not send email.
- Send email for sect or group invitations.
- Merge OAuth PKCE flows, sessions, refresh tokens, command receipts, or application invitations into `auth_challenges`.
- Add a generic challenge framework for every entity with an `expires_at` field.
- Add a website or admin screen for managing challenge policy.

## Approaches considered

1. **Keep purpose-specific tables and share helper code.** This keeps each schema narrow but retains several tables, cleanup paths, and duplicated expiry/attempt behavior.
2. **Use one stateful `auth_challenges` table with closed purposes.** This consolidates common expiry, attempts, and consumption while keeping purpose-specific proof logic in Identity use cases. This is the selected approach.
3. **Replace persisted challenges with signed pre-authentication tokens.** This avoids a challenge table but adds signing, key rotation, replay, and retry rules. It is not selected for this refactor.

## Challenge purposes and proof methods

`purpose` describes the action after successful verification. It must not encode the transport or proof format.

Initial closed purposes:

| Purpose | Meaning | Accepted proof |
|---|---|---|
| `mfa_login` | Password/OAuth succeeded; login is waiting for the user's configured second factor | TOTP or one recovery code |
| `password_reset` | Authorize a password reset | Email link or email code |
| `recovery_contact_verification` | Verify a pending recovery contact | Email link or email code |

`password_reset_link` and `password_reset_email_code` are not separate purposes: both perform the same password-reset action. Their proof format is represented separately. MFA login also has multiple possible proof methods, so its method is selected during verification rather than being a separate purpose.

There is **no sect/group invitation purpose** in this table. The existing `tenant_invitations` row is the invitation state for an existing account, with pending/accepted/declined/revoked/expired status and expiry. The user accepts it through the authenticated web/API flow. Any future group invitation is likewise owned by its application domain and shown in the web UI.

## `auth_challenges` data and behavior

Use explicit SQL columns and purpose-specific constraints/indexes; do not put the challenge state into a generic JSON `state` document.

The common record carries an ID, closed purpose, lifecycle status (`pending`, `consumed`, `superseded`, `expired`, `exhausted`), creation/expiry timestamps, failed-attempt count, and consumption/supersession timestamps. Purpose-specific columns bind the proof to the correct identity state:

- MFA login: user, TOTP credential, credential generation, user security version, pre-session, request idempotency/fingerprint, and the request metadata needed to issue the session safely.
- Password reset: user, verified recovery contact and contact version, user security version, proof format, keyed proof digest, and key ID.
- Recovery-contact verification: pending contact and contact version, contact action, proof format, keyed proof digest, and key ID.

Use nullable foreign keys only where a purpose does not need that relation, with `CHECK` constraints defining the required shape for each purpose. Add partial/compound indexes for active challenge lookup, expiry cleanup, and per-subject issuance limits.

Verification checks `expires_at` in the transaction; cleanup is housekeeping only. TTL remains purpose-specific, not one global duration: keep the current 5-minute MFA-login TTL and existing configured reset/contact-verification TTLs. A challenge is consumed at most once. Failed attempts increment atomically; five incorrect proofs exhaust that challenge, without locking the whole account. The user can restart login or request a new email proof subject to the separate resend policy. TOTP replay protection remains tied to `last_accepted_step` in the credential, so the same TOTP time step cannot be accepted again through a different challenge.

Each new email-code/link issuance creates a new challenge and supersedes the previous active proof for the same purpose/subject. The new challenge and its outbox event are written in one transaction. Enforce a five-minute minimum between user-requested email resends. Preserve the existing per-purpose send quotas: password reset is at most 3 per 15 minutes and 10 per day; recovery-contact verification is at most 5 per hour and 10 per day. Enforce these from retained challenge history under a lock on the owning user/contact. Forgot-password IP limits remain in the existing shared rate-limit boundary because an account may not exist. Outbox delivery retries reuse the same event and do not count as user resend requests.

## MFA credentials and recovery codes

The TOTP secret remains encrypted in `credentials.credential_data`; the authenticator's changing six-digit code is only submitted to the API and is not persisted.

Remove `auth_mfa_recovery_codes`. Store the generated recovery-code digests as a small list in the same TOTP credential data. Show raw codes once when MFA is enabled; never store or log the raw values. A recovery code is consumed by atomically removing its matching digest while holding/updating the credential row. Credential generation changes invalidate old recovery codes.

The `auth_mfa_challenges` state moves into `auth_challenges` with purpose `mfa_login`; it is not the TOTP secret or the code itself. Successful challenge consumption and session issuance remain in one transaction. Exact retry behavior continues to use the existing session-issuance command receipt.

## Security email through `outbox_events`

The outbox receives only security-email event types for password reset and recovery-contact verification. The payload is ordinary JSON containing only the recipient, raw one-time proof, template/locale identifiers, and expiry required to send the message. It is plaintext by explicit product choice for this version; the email worker must not log or expose payloads to unrelated event consumers.

Extend the outbox lifecycle narrowly to support payload erasure:

- Keep stable event identity and trace metadata, retry count, lease state, provider reference, and terminal timestamps.
- Add payload expiry/erasure tracking and a `cancelled` terminal state; represent erased payload as SQL `NULL`.
- Allow only a controlled transition that clears payload after successful send, when its challenge is superseded/revoked, or once the challenge/payload expires. Do not allow arbitrary payload rewrites.
- The email worker claims only the security-email event types, checks that the linked challenge is still current and unexpired, sends using the stable event ID as the provider idempotency key where supported, then clears payload on success.
- Retry is at-least-once. If the provider accepts a message but the worker loses the response and the provider does not support idempotency, a duplicate email is possible.
- During cutover, let the existing dispatcher drain `security_email_deliveries` to terminal state before dropping that table. Do not silently discard queued password-reset or contact-verification messages.

Logical deletion from PostgreSQL does not remove historical copies from backups/WAL immediately; this is accepted alongside plaintext payload storage for this version.

## Remove admin account invitations

Remove the Identity workflow that creates a new user in `invited` state and sends an account-activation email. This includes its Identity HTTP routes, use case, contracts, account-invitation delivery variant, invitation-purpose recovery-contact token handling, and invitation-only branches that become unused.

Keep sect/tenant invitations as in-app web flows. The current `tenant_invitations` table invites an existing global account; accepting the invitation creates/reactivates membership and assigns the tenant member role. The invitation is visible in the web app and does not send email. No `auth_challenges` row is created for it.

Group invitations remain owned by the application/web domain and are outside this Identity refactor. They are displayed in the web app and do not use email or `auth_challenges`.

Stop creating or activating new account-invited users. Before removing the `invited` user status or related persisted data, run a migration preflight for existing invited users and pending account-invitation records. If any remain, stop the destructive schema step and report their count for explicit cleanup; do not silently delete or activate those accounts. Remove the legacy status only after the preflight is clear.

## Migration and rollout

- Create `auth_challenges` with purpose checks, proof-format checks, state checks, and indexes.
- Backfill live `auth_mfa_challenges`, `password_reset_tokens`, and `recovery_contact_verification_tokens` while preserving IDs, digests/key IDs, expiry, attempts, and consumed/superseded status.
- Drain the old `security_email_deliveries` worker to terminal state before dropping that table; its ciphertext cannot be converted by SQL-only migration into plaintext outbox payload.
- Add the outbox payload-erasure transition and security-email worker before switching all writers to outbox.
- Remove obsolete invitation routes/services and perform a preflight for existing `invited` users and pending account-invitation data before dropping related schema values.
- Keep `oauth_flows`, `tenant_invitations`, sessions, refresh tokens, and command receipts unchanged.

## Acceptance criteria

1. The three proof tables are replaced by `auth_challenges`; invalid purpose/proof combinations cannot be persisted.
2. Password-reset link and email-code proofs use the same `password_reset` purpose while retaining their distinct verifier behavior.
3. MFA accepts one TOTP step or one recovery digest only once; raw TOTP/recovery codes are never persisted.
4. Password reset and recovery-contact email events are created transactionally with their challenge and can be retried, cancelled, expired, and payload-cleared without losing trace metadata.
5. Email resend limits, challenge attempt limits, and outbox retries remain distinct and cannot bypass one another.
6. Identity no longer creates `invited` accounts or sends activation mail. Sect/tenant invitations remain visible in the web app and continue to require an existing authenticated account to accept.
7. OAuth flow, session, refresh, authorization, and tenant-invitation behavior remain intact.
