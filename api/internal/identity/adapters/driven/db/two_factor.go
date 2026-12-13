package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
)

const twoFactorRepositoryName = "two-factor"

type TwoFactorRepository struct{ client *dbent.EntClient }

func NewTwoFactorRepository(client *dbent.EntClient) ports.TwoFactorRepository {
	return &TwoFactorRepository{client: client}
}

func (repository *TwoFactorRepository) GetCredentialForUser(
	ctx context.Context,
	userID uuid.UUID,
) (*entity.Credential, error) {
	if repository == nil || repository.client == nil || ctx == nil || userID == uuid.Nil {
		return nil, fmt.Errorf("%s: invalid credential lookup", twoFactorRepositoryName)
	}
	if _, err := platformtx.Client(ctx, nil); err == nil {
		rows, err := repository.client.DB(ctx).User.QueryContext(ctx,
			`SELECT id FROM users WHERE id = $1 FOR UPDATE`, userID)
		if err != nil {
			return nil, fmt.Errorf("%s: lock account for credential lookup: %w", twoFactorRepositoryName, err)
		}
		defer func() { _ = rows.Close() }()
		if !rows.Next() {
			if err := rows.Err(); err != nil {
				return nil, fmt.Errorf("%s: lock account for credential lookup: %w", twoFactorRepositoryName, err)
			}
			return nil, nil
		}
		var lockedUserID uuid.UUID
		if err := rows.Scan(&lockedUserID); err != nil {
			return nil, fmt.Errorf("%s: scan locked account: %w", twoFactorRepositoryName, err)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("%s: lock account for credential lookup: %w", twoFactorRepositoryName, err)
		}
		if lockedUserID != userID {
			return nil, fmt.Errorf("%s: locked unexpected account", twoFactorRepositoryName)
		}
		if err := rows.Close(); err != nil {
			return nil, fmt.Errorf("%s: close account lock rows: %w", twoFactorRepositoryName, err)
		}
	} else if !errors.Is(err, platformtx.ErrTransactionRequired) {
		return nil, err
	}
	query := `SELECT id, user_id, "type", credential_data, version, active, created_at, updated_at
		FROM credentials WHERE user_id = $1 AND "type" = 'totp' AND deleted_at IS NULL`
	if _, err := platformtx.Client(ctx, nil); err == nil {
		query += " FOR UPDATE"
	} else if !errors.Is(err, platformtx.ErrTransactionRequired) {
		return nil, err
	}
	rows, err := repository.client.DB(ctx).Credential.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("%s: read credential: %w", twoFactorRepositoryName, err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("%s: read credential: %w", twoFactorRepositoryName, err)
		}
		return nil, nil
	}
	var record entity.Credential
	var payload []byte
	if err := rows.Scan(
		&record.ID, &record.UserID, &record.Type, &payload, &record.Version,
		&record.Active, &record.CreatedAt, &record.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("%s: scan credential: %w", twoFactorRepositoryName, err)
	}
	if rows.Next() {
		return nil, fmt.Errorf("%s: user has multiple TOTP credentials", twoFactorRepositoryName)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: read credential: %w", twoFactorRepositoryName, err)
	}
	if len(payload) != 0 {
		if err := json.Unmarshal(payload, &record.CredentialData); err != nil {
			return nil, fmt.Errorf("%s: decode credential state: %w", twoFactorRepositoryName, err)
		}
	}
	return &record, nil
}

func (repository *TwoFactorRepository) CreateCredential(
	ctx context.Context,
	credential *entity.Credential,
) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil || credential == nil ||
		credential.ID == uuid.Nil || credential.UserID == uuid.Nil || credential.Type != "totp" || credential.Version != 1 {
		return false, fmt.Errorf("%s: invalid credential create", twoFactorRepositoryName)
	}
	if err := requireTwoFactorTransaction(ctx); err != nil {
		return false, err
	}
	payload, err := json.Marshal(credential.CredentialData)
	if err != nil {
		return false, fmt.Errorf("%s: encode credential state: %w", twoFactorRepositoryName, err)
	}
	result, err := repository.client.DB(ctx).Credential.ExecContext(ctx, `
		INSERT INTO credentials (id, user_id, "type", credential_data, version, active, created_at, updated_at)
		VALUES ($1, $2, 'totp', $3::jsonb, 1, TRUE, clock_timestamp(), clock_timestamp())
		ON CONFLICT (user_id, "type") DO NOTHING`, credential.ID, credential.UserID, payload)
	if err != nil {
		return false, commonent.MapEntError(err, twoFactorRepositoryName)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("%s: read credential create result: %w", twoFactorRepositoryName, err)
	}
	return count == 1, nil
}

func (repository *TwoFactorRepository) UpdateCredentialCAS(
	ctx context.Context,
	credential *entity.Credential,
	expectedVersion int64,
) error {
	if repository == nil || repository.client == nil || ctx == nil || credential == nil ||
		credential.ID == uuid.Nil || credential.UserID == uuid.Nil || credential.Type != "totp" ||
		expectedVersion < 1 || credential.Version != expectedVersion+1 {
		return fmt.Errorf("%s: invalid credential update", twoFactorRepositoryName)
	}
	if err := requireTwoFactorTransaction(ctx); err != nil {
		return err
	}
	payload, err := json.Marshal(credential.CredentialData)
	if err != nil {
		return fmt.Errorf("%s: encode credential state: %w", twoFactorRepositoryName, err)
	}
	result, err := repository.client.DB(ctx).Credential.ExecContext(ctx, `
		UPDATE credentials
		SET credential_data = $1::jsonb, version = $2, active = $3, updated_at = clock_timestamp()
		WHERE id = $4 AND user_id = $5 AND "type" = 'totp'
			AND version = $6 AND deleted_at IS NULL`,
		payload, credential.Version, credential.Active, credential.ID, credential.UserID, expectedVersion)
	if err != nil {
		return commonent.MapEntError(err, twoFactorRepositoryName)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: read credential update result: %w", twoFactorRepositoryName, err)
	}
	if count != 1 {
		return ports.ErrCredentialConflict
	}
	return nil
}

func (repository *TwoFactorRepository) FindChallenge(
	ctx context.Context,
	selector ports.MFAChallengeSelector,
) (*entity.MFAChallenge, error) {
	if repository == nil || repository.client == nil || ctx == nil || selector.IdempotencyKey == uuid.Nil ||
		selector.PreSessionID == uuid.Nil {
		return nil, fmt.Errorf("%s: invalid challenge selector", twoFactorRepositoryName)
	}
	loginMethod, validPurpose := mfaLoginMethod(selector.Purpose)
	if !validPurpose {
		return nil, fmt.Errorf("%s: invalid login purpose", twoFactorRepositoryName)
	}
	query := `SELECT id, user_id, credential_id, credential_generation, user_security_version,
		login_method, request_or_ticket_id, pre_session_id, idempotency_key,
		request_fingerprint, user_agent, ip_hash, expires_at, consumed_at
		FROM auth_challenges WHERE purpose = 'mfa_login' AND login_method = $1
		AND pre_session_id = $2 AND idempotency_key = $3
		AND status IN ('pending', 'consumed')`
	args := []any{loginMethod, selector.PreSessionID, selector.IdempotencyKey}
	if selector.UserID != uuid.Nil {
		query += " AND user_id = $4"
		args = append(args, selector.UserID)
	}
	if selector.RequestOrTicketID != uuid.Nil {
		query += fmt.Sprintf(" AND request_or_ticket_id = $%d", len(args)+1)
		args = append(args, selector.RequestOrTicketID)
	} else if selector.Purpose == entity.SessionIssuanceOAuthLogin {
		return nil, fmt.Errorf("%s: OAuth challenge requires ticket identity", twoFactorRepositoryName)
	} else {
		query += " AND request_or_ticket_id IS NULL"
	}
	rows, err := repository.client.DB(ctx).AuthSession.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: read challenge: %w", twoFactorRepositoryName, err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("%s: read challenge: %w", twoFactorRepositoryName, err)
		}
		return nil, nil
	}
	challenge, err := scanMFAChallenge(rows)
	if err != nil {
		return nil, fmt.Errorf("%s: scan challenge: %w", twoFactorRepositoryName, err)
	}
	if rows.Next() {
		return nil, fmt.Errorf("%s: duplicate command challenges", twoFactorRepositoryName)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: read challenge: %w", twoFactorRepositoryName, err)
	}
	return challenge, nil
}

func (repository *TwoFactorRepository) GetChallenge(
	ctx context.Context,
	id uuid.UUID,
	forUpdate bool,
) (*entity.MFAChallenge, error) {
	if repository == nil || repository.client == nil || ctx == nil || id == uuid.Nil {
		return nil, fmt.Errorf("%s: invalid challenge lookup", twoFactorRepositoryName)
	}
	query := `SELECT id, user_id, credential_id, credential_generation, user_security_version,
		purpose, request_or_ticket_id, pre_session_id, idempotency_key,
		request_fingerprint, user_agent, ip_hash, expires_at, consumed_at
		FROM auth_challenges WHERE id = $1 AND purpose = 'mfa_login'
		AND status IN ('pending', 'consumed')`
	if forUpdate {
		if err := requireTwoFactorTransaction(ctx); err != nil {
			return nil, err
		}
		query += " FOR UPDATE"
	}
	rows, err := repository.client.DB(ctx).AuthSession.QueryContext(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("%s: read challenge: %w", twoFactorRepositoryName, err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("%s: read challenge: %w", twoFactorRepositoryName, err)
		}
		return nil, nil
	}
	challenge, err := scanMFAChallenge(rows)
	if err != nil {
		return nil, fmt.Errorf("%s: scan challenge: %w", twoFactorRepositoryName, err)
	}
	return challenge, nil
}

func (repository *TwoFactorRepository) CreateChallenge(
	ctx context.Context,
	challenge *entity.MFAChallenge,
) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil || !validMFAChallenge(challenge) {
		return false, fmt.Errorf("%s: invalid challenge create", twoFactorRepositoryName)
	}
	if err := requireTwoFactorTransaction(ctx); err != nil {
		return false, err
	}
	loginMethod, validPurpose := mfaLoginMethod(challenge.Purpose)
	if !validPurpose {
		return false, fmt.Errorf("%s: invalid login purpose", twoFactorRepositoryName)
	}
	result, err := repository.client.DB(ctx).AuthChallenge.ExecContext(ctx, `
		INSERT INTO auth_challenges (
			id, purpose, status, login_method, user_id, credential_id, credential_generation,
			user_security_version, request_or_ticket_id, pre_session_id, idempotency_key,
			request_fingerprint, user_agent, ip_hash, expires_at, created_at, updated_at
		) VALUES ($1, 'mfa_login', 'pending', $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, clock_timestamp(), clock_timestamp())
		ON CONFLICT DO NOTHING`,
		challenge.ID, loginMethod, challenge.UserID, challenge.CredentialID, challenge.CredentialGeneration,
		challenge.UserSecurityVersion, challenge.RequestOrTicketID,
		challenge.PreSessionID, challenge.IdempotencyKey, challenge.RequestFingerprint,
		challenge.UserAgent, challenge.IPHash, challenge.ExpiresAt.UTC())
	if err != nil {
		return false, commonent.MapEntError(err, twoFactorRepositoryName)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("%s: read challenge create result: %w", twoFactorRepositoryName, err)
	}
	return count == 1, nil
}

func (repository *TwoFactorRepository) ConsumeChallenge(ctx context.Context, id uuid.UUID, at time.Time) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil || id == uuid.Nil || at.IsZero() {
		return false, fmt.Errorf("%s: invalid challenge consume", twoFactorRepositoryName)
	}
	if err := requireTwoFactorTransaction(ctx); err != nil {
		return false, err
	}
	result, err := repository.client.DB(ctx).AuthChallenge.ExecContext(ctx, `
		UPDATE auth_challenges SET status = 'consumed', consumed_at = $2, updated_at = clock_timestamp()
		WHERE id = $1 AND purpose = 'mfa_login' AND status = 'pending' AND expires_at > $2`, id, at.UTC())
	if err != nil {
		return false, commonent.MapEntError(err, twoFactorRepositoryName)
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func (repository *TwoFactorRepository) RecordFailedAttempt(
	ctx context.Context,
	id uuid.UUID,
	at time.Time,
) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil || id == uuid.Nil || at.IsZero() {
		return false, fmt.Errorf("%s: invalid challenge attempt", twoFactorRepositoryName)
	}
	if err := requireTwoFactorTransaction(ctx); err != nil {
		return false, err
	}
	result, err := repository.client.DB(ctx).AuthChallenge.ExecContext(ctx, `
		UPDATE auth_challenges
		SET attempt_count = attempt_count + 1,
			status = CASE WHEN attempt_count + 1 >= 5 THEN 'exhausted' ELSE status END,
			exhausted_at = CASE WHEN attempt_count + 1 >= 5 THEN $2 ELSE exhausted_at END,
			last_attempt_at = $2,
			updated_at = clock_timestamp()
		WHERE id = $1 AND purpose = 'mfa_login' AND status = 'pending'
			AND expires_at > $2 AND attempt_count < 5`, id, at.UTC())
	if err != nil {
		return false, commonent.MapEntError(err, twoFactorRepositoryName)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("%s: read failed challenge attempt result: %w", twoFactorRepositoryName, err)
	}
	return count == 1, nil
}

func (repository *TwoFactorRepository) InvalidateChallenges(ctx context.Context, userID, credentialID uuid.UUID, at time.Time) error {
	if repository == nil || repository.client == nil || ctx == nil || userID == uuid.Nil || credentialID == uuid.Nil || at.IsZero() {
		return fmt.Errorf("%s: invalid challenge invalidation", twoFactorRepositoryName)
	}
	if err := requireTwoFactorTransaction(ctx); err != nil {
		return err
	}
	_, err := repository.client.DB(ctx).AuthChallenge.ExecContext(ctx, `
		UPDATE auth_challenges SET status = 'superseded', superseded_at = $3, updated_at = clock_timestamp()
		WHERE user_id = $1 AND credential_id = $2 AND purpose = 'mfa_login' AND status = 'pending'`, userID, credentialID, at.UTC())
	if err != nil {
		return commonent.MapEntError(err, twoFactorRepositoryName)
	}
	return nil
}

func (repository *TwoFactorRepository) RequireRecentReauthentication(
	ctx context.Context,
	userID, sessionID uuid.UUID,
	recentAfter time.Time,
) error {
	if repository == nil || repository.client == nil || ctx == nil || userID == uuid.Nil ||
		sessionID == uuid.Nil || recentAfter.IsZero() {
		return fmt.Errorf("%s: invalid recent-authentication check", twoFactorRepositoryName)
	}
	if err := requireTwoFactorTransaction(ctx); err != nil {
		return err
	}
	rows, err := repository.client.DB(ctx).AuthSession.QueryContext(ctx, `
		SELECT last_reauthenticated_at
		FROM auth_sessions
		WHERE id = $1 AND user_id = $2 AND status = 'active'
			AND idle_expires_at > clock_timestamp() AND absolute_expires_at > clock_timestamp()
		FOR SHARE`, sessionID, userID)
	if err != nil {
		return fmt.Errorf("%s: read reauthentication time: %w", twoFactorRepositoryName, err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return fmt.Errorf("%s: read reauthentication time: %w", twoFactorRepositoryName, err)
		}
		return ports.ErrRecoveryContactRecentAuthenticationRequired
	}
	var last time.Time
	if err := rows.Scan(&last); err != nil {
		return fmt.Errorf("%s: scan reauthentication time: %w", twoFactorRepositoryName, err)
	}
	if last.UTC().Before(recentAfter.UTC()) {
		return ports.ErrRecoveryContactRecentAuthenticationRequired
	}
	return rows.Err()
}

type mfaRowScanner interface{ Scan(...any) error }

func scanMFAChallenge(scanner mfaRowScanner) (*entity.MFAChallenge, error) {
	var challenge entity.MFAChallenge
	var purpose string
	var requestID uuid.NullUUID
	var consumedAt sql.NullTime
	if err := scanner.Scan(
		&challenge.ID, &challenge.UserID, &challenge.CredentialID,
		&challenge.CredentialGeneration, &challenge.UserSecurityVersion,
		&purpose, &requestID, &challenge.PreSessionID, &challenge.IdempotencyKey,
		&challenge.RequestFingerprint, &challenge.UserAgent, &challenge.IPHash,
		&challenge.ExpiresAt, &consumedAt,
	); err != nil {
		return nil, err
	}
	challenge.Purpose = sessionIssuancePurpose(purpose)
	if requestID.Valid {
		id := requestID.UUID
		challenge.RequestOrTicketID = &id
	}
	if consumedAt.Valid {
		value := consumedAt.Time.UTC()
		challenge.ConsumedAt = &value
	}
	return &challenge, nil
}

func validMFAChallenge(challenge *entity.MFAChallenge) bool {
	if challenge == nil || challenge.ID == uuid.Nil || challenge.UserID == uuid.Nil ||
		challenge.CredentialID == uuid.Nil || challenge.CredentialGeneration == 0 ||
		challenge.UserSecurityVersion == 0 || challenge.PreSessionID == uuid.Nil ||
		challenge.IdempotencyKey == uuid.Nil || len(challenge.RequestFingerprint) == 0 ||
		len(challenge.RequestFingerprint) > 16<<10 || len(challenge.IPHash) != 0 && len(challenge.IPHash) != 32 ||
		challenge.ExpiresAt.IsZero() {
		return false
	}
	switch challenge.Purpose {
	case entity.SessionIssuancePasswordLogin:
		return challenge.RequestOrTicketID == nil
	case entity.SessionIssuanceOAuthLogin:
		return challenge.RequestOrTicketID != nil && *challenge.RequestOrTicketID != uuid.Nil
	default:
		return false
	}
}

func mfaLoginMethod(purpose entity.SessionIssuancePurpose) (string, bool) {
	switch purpose {
	case entity.SessionIssuancePasswordLogin:
		return "password", true
	case entity.SessionIssuanceOAuthLogin:
		return "oauth", true
	default:
		return "", false
	}
}

func sessionIssuancePurpose(method string) entity.SessionIssuancePurpose {
	switch method {
	case "password":
		return entity.SessionIssuancePasswordLogin
	case "oauth":
		return entity.SessionIssuanceOAuthLogin
	default:
		return ""
	}
}

func requireTwoFactorTransaction(ctx context.Context) error {
	if _, err := platformtx.Client(ctx, nil); err != nil {
		return err
	}
	return nil
}
