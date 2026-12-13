package db

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/ent/generate"
)

const (
	contestLifecycleReceiptType    = "contest.lifecycle.v1"
	contestRegistrationReceiptType = "contest.registration.v1"
	contestLifecycleScopeType      = "contest"
	contestRegistrationScopeType   = "contest_registration"
)

var ErrInvalidContestCommandReceipt = errors.New("invalid contest command receipt")

func loadContestCommandReceipt(
	ctx context.Context,
	client *generate.Client,
	receiptType, scopeType, scopeID string,
	commandID uuid.UUID,
	commandHash [32]byte,
) (json.RawMessage, bool, error) {
	rows, err := client.CommandReceipt.QueryContext(ctx, `
SELECT request_fingerprint, result_payload
FROM command_receipts
WHERE receipt_type = $1 AND scope_type = $2 AND scope_id = $3 AND idempotency_key = $4
FOR UPDATE`, receiptType, scopeType, scopeID, commandID)
	if err != nil {
		return nil, false, fmt.Errorf("read contest command receipt: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, false, err
		}
		return nil, false, nil
	}
	var storedHash, payload []byte
	if err := rows.Scan(&storedHash, &payload); err != nil {
		return nil, false, fmt.Errorf("scan contest command receipt: %w", err)
	}
	if rows.Next() {
		return nil, false, ErrInvalidContestCommandReceipt
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(storedHash) != len(commandHash) || subtle.ConstantTimeCompare(storedHash, commandHash[:]) != 1 {
		return nil, false, entity.ErrContestCommandConflict
	}
	if !json.Valid(payload) {
		return nil, false, ErrInvalidContestCommandReceipt
	}
	return json.RawMessage(payload), true, nil
}

func storeContestCommandReceipt(
	ctx context.Context,
	client *generate.Client,
	receiptType, scopeType, scopeID string,
	commandID uuid.UUID,
	commandHash [32]byte,
	result any,
) error {
	if commandID == uuid.Nil || commandHash == ([32]byte{}) || receiptType == "" || scopeType == "" || scopeID == "" {
		return ErrInvalidContestCommandReceipt
	}
	payload, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("encode contest command receipt: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("create contest command receipt identity: %w", err)
	}
	_, err = client.CommandReceipt.ExecContext(ctx, `
INSERT INTO command_receipts
	(id, receipt_type, scope_type, scope_id, idempotency_key, request_fingerprint,
	 result_payload, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, clock_timestamp(), clock_timestamp())`,
		id, receiptType, scopeType, scopeID, commandID, commandHash[:], string(payload))
	if err != nil {
		return fmt.Errorf("store contest command receipt: %w", err)
	}
	return nil
}

func decodeContestCommandReceipt[T any](payload json.RawMessage) (T, error) {
	var result T
	if len(payload) == 0 || json.Unmarshal(payload, &result) != nil {
		return result, ErrInvalidContestCommandReceipt
	}
	return result, nil
}
