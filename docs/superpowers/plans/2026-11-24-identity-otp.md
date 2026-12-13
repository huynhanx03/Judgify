# Judgify TOTP and email recovery implementation plan

**Goal:** Let users enroll an authenticator, complete password or OAuth login with a second factor, and reset a password with a code delivered to a verified recovery address.

**Baseline:** [TOTP design](../specs/2026-11-24-totp-two-factor-design.md). The email-code step extends its recovery section. The proposed first consumer of email OTP is password reset. Existing reset links remain valid through their normal lifetime. Email login would be a separate product decision. New anti-spam features, Redis and passkeys are outside this plan.

**Delivery order:** Backend first. Judgify already resolves go-common locally through api/go.mod. Confirm that the published go-common dependency contains the new packages before shipping a build that uses the published module.

**Status:** Implementation is complete across go-common, Judgify API, migrations, and website. Focused checks pass. Staging acceptance remains open because it requires the deployed Resend and OAuth configuration.

### Task 1 — Add the authenticator SDK to go-common

- [x] Keep the existing pkg/security/otp API for delivered eight-digit codes. Add pkg/security/totp using pquerna/otp. Expose generation of a secret, rendering enrollment data from an existing secret, and verification at a supplied time returning the matched time step. Separate generation from rendering so retrying setup can display the same QR.
- [x] Implement the spec profile: six ASCII digits, 30-second steps, SHA-1, 20 random bytes, at most one adjacent step each way. Render PNG locally. Preserve leading zeros in codes.
- [x] Verify published TOTP vectors, clock boundaries, leading zeros and the QR secret. `go test ./pkg/security/otp ./pkg/security/totp` passes in go-common.

### Task 2 — Persist enrollment and recovery in Judgify

- [x] Extend the Ent schema and versioned migrations under api/internal/ent. Reuse the unique user/type credential for pending and active TOTP, and use transactional records for login challenges and single-use recovery codes. Bind challenges to the user, pre-session, credential generation, user security version and expiry. Keep credential generation stable across ordinary successful verifications.
- [x] Add use cases and Gin routes for POST /auth/2fa/totp/setup, /confirm and /disable. Require recent authentication and existing CSRF protection. Encrypt the TOTP secret with a versioned key. Setup is session-bound and repeatable for the same pending enrollment; responses use Cache-Control: no-store.
- [x] Confirm within 10 minutes, record the accepted step, activate the credential and issue 10 independently random recovery codes in one transaction. Store only their digests. Disable accepts fresh TOTP or recovery-code proof and invalidates the secret, recovery codes and outstanding challenges. Audit event types and outcomes only.
- [x] Verify HTTP behavior and Ent/PostgreSQL persistence, ownership, expiry and single-use recovery state.

### Task 3 — Gate both login paths before session issuance

- [x] Change password and OAuth login to return either an issued session or an MFA challenge after the first factor succeeds. Preserve the existing successful login contract for users without active TOTP.
- [x] Enforce the MFA gate before session, issuance receipt, or cookies are created. OAuth challenge state is bound to its completion ticket and pre-session.
- [x] Implement POST /auth/2fa/verify with pre-session, CSRF, account/security state and expiry checks. Consume the challenge and either advance the last accepted TOTP step or consume a recovery code in the session issuance transaction. Write cookies after commit and preserve issuance retry behavior.
- [x] Verify password and OAuth challenge paths, TOTP replay, recovery-code single use, and absence of a pre-MFA session.

### Task 4 — Add emailed codes to the existing password-reset flow

- [x] Extend forgot-password with an email-code mode while retaining the existing link contract. Generate an opaque challenge ID for eligible and decoy responses; the public response does not reveal account eligibility.
- [x] Issue codes through `otp.Client` with a dedicated derived HMAC key. Bind the digest to challenge and purpose, encrypt the delivery payload, and preserve link-format records for outstanding reset links.
- [x] Deliver codes through the existing Resend path. Retries reuse the same encrypted delivery payload. Plaintext codes are excluded from verification records, responses and normal logs.
- [x] Reset accepts exactly one proof (link token or email challenge plus eight-digit code); consume it transactionally and retain existing password/session invalidation behavior and TOTP enrollment.
- [x] Verify single-use code consumption, indistinguishable public response shape, proof validation and legacy reset-token handling through focused tests.

### Task 5 — Connect the website and run acceptance

- [x] Add website setup, confirmation, recovery-code display and disable UI. Show QR and manual key from one response, keep setup material in screen memory and show recovery codes only after confirmation.
- [x] Add a shared MFA verification screen for password and OAuth flows. Add email-code forgot/reset screens, preserve old reset links, keep codes as strings and localize user-facing messages.
- [ ] Deploy with the configured secrets and migrations, then exercise enrollment, password/OAuth login, recovery-code login, password reset and key rotation against staging. This needs the real staging Resend/OAuth configuration.
