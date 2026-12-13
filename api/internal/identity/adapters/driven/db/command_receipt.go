package db

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/commandreceipt"
)

const (
	commandReceiptRefresh         = "auth.refresh.v1"
	commandReceiptSessionIssuance = "auth.session_issuance.v1"
	commandReceiptSessionCommand  = "auth.session_command.v1"
	commandReceiptRecoveryContact = "auth.recovery_contact.v1"
)

type commandReceiptInput struct {
	id                 uuid.UUID
	receiptType        string
	scopeType          string
	scopeID            string
	tenantID           *uuid.UUID
	idempotencyKey     uuid.UUID
	requestFingerprint []byte
	fingerprintKeyID   *string
	resultPayload      []byte
	resultMetadata     []byte
	responseCiphertext []byte
	encryptionKeyID    *string
	expiresAt          *time.Time
	recoveredAt        *time.Time
	erasedAt           *time.Time
	auditID            *uuid.UUID
	createdAt          time.Time
	updatedAt          time.Time
}

func createCommandReceipt(
	ctx context.Context,
	client *generate.Client,
	input commandReceiptInput,
) (*generate.CommandReceipt, error) {
	if ctx == nil || client == nil || input.id == uuid.Nil || input.receiptType == "" ||
		input.scopeType == "" || input.scopeID == "" || input.idempotencyKey == uuid.Nil ||
		((len(input.resultPayload) == 0) == (len(input.responseCiphertext) == 0)) ||
		(len(input.responseCiphertext) > 0 && (input.encryptionKeyID == nil || *input.encryptionKeyID == "")) ||
		(input.fingerprintKeyID != nil && len(input.requestFingerprint) == 0) {
		return nil, errors.New("invalid command receipt")
	}
	create := client.CommandReceipt.Create().
		SetID(input.id).
		SetReceiptType(input.receiptType).
		SetScopeType(input.scopeType).
		SetScopeID(input.scopeID).
		SetNillableTenantID(input.tenantID).
		SetIdempotencyKey(input.idempotencyKey).
		SetNillableFingerprintKeyID(input.fingerprintKeyID).
		SetNillableEncryptionKeyID(input.encryptionKeyID).
		SetNillableExpiresAt(input.expiresAt).
		SetNillableRecoveredAt(input.recoveredAt).
		SetNillableErasedAt(input.erasedAt).
		SetNillableAuditID(input.auditID)
	if len(input.requestFingerprint) > 0 {
		create.SetRequestFingerprint(append([]byte(nil), input.requestFingerprint...))
	}
	if len(input.resultPayload) > 0 {
		create.SetResultPayload(jsontext.Value(append([]byte(nil), input.resultPayload...)))
	}
	if len(input.resultMetadata) > 0 {
		create.SetResultMetadata(jsontext.Value(append([]byte(nil), input.resultMetadata...)))
	}
	if len(input.responseCiphertext) > 0 {
		create.SetResponseCiphertext(append([]byte(nil), input.responseCiphertext...))
	}
	if !input.createdAt.IsZero() {
		create.SetCreatedAt(input.createdAt.UTC())
	}
	if !input.updatedAt.IsZero() {
		create.SetUpdatedAt(input.updatedAt.UTC())
	}
	return create.Save(ctx)
}

func findCommandReceipt(
	ctx context.Context,
	client *generate.Client,
	receiptType, scopeType, scopeID string,
	idempotencyKey uuid.UUID,
	forUpdate bool,
) (*generate.CommandReceipt, bool, error) {
	if ctx == nil || client == nil || receiptType == "" || scopeType == "" ||
		scopeID == "" || idempotencyKey == uuid.Nil {
		return nil, false, errors.New("invalid command receipt selector")
	}
	query := client.CommandReceipt.Query().Where(
		commandreceipt.ReceiptTypeEQ(receiptType),
		commandreceipt.ScopeTypeEQ(scopeType),
		commandreceipt.ScopeIDEQ(scopeID),
		commandreceipt.IdempotencyKeyEQ(idempotencyKey),
	)
	if forUpdate {
		query.ForUpdate()
	}
	record, err := query.Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return record, true, nil
}
