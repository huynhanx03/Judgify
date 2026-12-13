package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/go-common/pkg/common/apperr"
	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/commandreceipt"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const issuanceReceiptRepoName = "session issuance receipt"

type SessionIssuanceReceiptRepository struct {
	client *dbent.EntClient
}

type issuanceReceiptMetadata struct {
	Purpose           entity.SessionIssuancePurpose `json:"purpose"`
	RequestOrTicketID *uuid.UUID                    `json:"request_or_ticket_id,omitempty"`
	UserID            *uuid.UUID                    `json:"user_id,omitempty"`
	PreSessionID      *uuid.UUID                    `json:"pre_session_id,omitempty"`
	SessionID         uuid.UUID                     `json:"session_id"`
	RefreshTokenID    uuid.UUID                     `json:"refresh_token_id"`
	TraitOfferID      *uuid.UUID                    `json:"trait_offer_id,omitempty"`
	OfferChecksum     []byte                        `json:"offer_checksum,omitempty"`
}

func NewSessionIssuanceReceiptRepository(client *dbent.EntClient) ports.SessionIssuanceReceiptRepository {
	return &SessionIssuanceReceiptRepository{client: client}
}

func (repository *SessionIssuanceReceiptRepository) Get(
	ctx context.Context,
	selector ports.IssuanceReceiptSelector,
) (*entity.SessionIssuanceReceipt, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		selector.IdempotencyKey == uuid.Nil {
		return nil, fmt.Errorf("%s: invalid selector", issuanceReceiptRepoName)
	}
	scopeID, err := issuanceReceiptScope(
		selector.Purpose,
		uuidPointer(selector.UserID),
		uuidPointer(selector.PreSessionID),
		uuidPointer(selector.RequestID),
	)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid scope", issuanceReceiptRepoName)
	}
	record, found, err := findCommandReceipt(
		ctx,
		repository.client.DB(ctx),
		commandReceiptSessionIssuance,
		string(selector.Purpose),
		scopeID,
		selector.IdempotencyKey,
		false,
	)
	if err != nil {
		return nil, commonent.MapEntError(err, issuanceReceiptRepoName)
	}
	if !found {
		return nil, apperr.New(apperr.CodeNotFound, "session issuance receipt not found", nil)
	}
	result, err := issuanceReceiptEntity(record)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid stored receipt", issuanceReceiptRepoName)
	}
	if result.Purpose != selector.Purpose || result.IdempotencyKey != selector.IdempotencyKey {
		return nil, fmt.Errorf("%s: stored scope mismatch", issuanceReceiptRepoName)
	}
	return result, nil
}

func (repository *SessionIssuanceReceiptRepository) Create(
	ctx context.Context,
	receipt *entity.SessionIssuanceReceipt,
) error {
	registration := receipt != nil && (receipt.Purpose == entity.SessionIssuancePasswordRegistration ||
		receipt.Purpose == entity.SessionIssuanceOAuthRegistration)
	hasOfferEvidence := receipt != nil && (receipt.TraitOfferID != nil || len(receipt.OfferChecksum) != 0)
	hasOffer := receipt != nil && receipt.TraitOfferID != nil &&
		*receipt.TraitOfferID != uuid.Nil && len(receipt.OfferChecksum) == 32
	if repository == nil || repository.client == nil || ctx == nil || receipt == nil ||
		receipt.ID == uuid.Nil || receipt.IdempotencyKey == uuid.Nil ||
		receipt.SessionID == uuid.Nil || receipt.RefreshTokenID == uuid.Nil ||
		len(receipt.RecoveryCiphertext) == 0 || receipt.KeyID == "" || receipt.ExpiresAt.IsZero() ||
		(hasOfferEvidence && !hasOffer) || (!registration && hasOffer) {
		return fmt.Errorf("%s: invalid create input", issuanceReceiptRepoName)
	}
	scopeID, err := issuanceReceiptScope(
		receipt.Purpose, receipt.UserID, receipt.PreSessionID, receipt.RequestOrTicketID,
	)
	if err != nil {
		return fmt.Errorf("%s: invalid create scope", issuanceReceiptRepoName)
	}
	metadata, err := json.Marshal(issuanceReceiptMetadata{
		Purpose: receipt.Purpose, RequestOrTicketID: receipt.RequestOrTicketID,
		UserID: receipt.UserID, PreSessionID: receipt.PreSessionID,
		SessionID: receipt.SessionID, RefreshTokenID: receipt.RefreshTokenID,
		TraitOfferID: receipt.TraitOfferID, OfferChecksum: receipt.OfferChecksum,
	})
	if err != nil {
		return fmt.Errorf("%s: encode metadata: %w", issuanceReceiptRepoName, err)
	}
	_, err = createCommandReceipt(ctx, repository.client.DB(ctx), commandReceiptInput{
		id: receipt.ID, receiptType: commandReceiptSessionIssuance,
		scopeType: string(receipt.Purpose), scopeID: scopeID,
		idempotencyKey:     receipt.IdempotencyKey,
		requestFingerprint: append([]byte(nil), receipt.RequestFingerprint...),
		fingerprintKeyID:   copyStringPointer(receipt.FingerprintKeyID),
		resultMetadata:     metadata,
		responseCiphertext: append([]byte(nil), receipt.RecoveryCiphertext...),
		encryptionKeyID:    copyStringPointer(&receipt.KeyID),
		expiresAt:          &receipt.ExpiresAt, recoveredAt: utcTimePointer(receipt.RecoveredAt),
		erasedAt:  utcTimePointer(receipt.ErasedAt),
		createdAt: receipt.CreatedAt, updatedAt: receipt.UpdatedAt,
	})
	if err != nil {
		return commonent.MapEntError(err, issuanceReceiptRepoName)
	}
	return nil
}

func (repository *SessionIssuanceReceiptRepository) MarkRecovered(
	ctx context.Context,
	id uuid.UUID,
	recoveredAt time.Time,
) error {
	if repository == nil || repository.client == nil || ctx == nil || id == uuid.Nil || recoveredAt.IsZero() {
		return fmt.Errorf("%s: invalid recovery marker", issuanceReceiptRepoName)
	}
	_, err := repository.client.DB(ctx).CommandReceipt.Update().Where(
		commandreceipt.ID(id),
		commandreceipt.ReceiptTypeEQ(commandReceiptSessionIssuance),
		commandreceipt.ErasedAtIsNil(),
		commandreceipt.ExpiresAtGT(recoveredAt.UTC()),
	).SetRecoveredAt(recoveredAt.UTC()).Save(ctx)
	if err != nil {
		return commonent.MapEntError(err, issuanceReceiptRepoName)
	}
	return nil
}

func issuanceReceiptScope(
	purpose entity.SessionIssuancePurpose,
	userID, preSessionID, requestID *uuid.UUID,
) (string, error) {
	switch purpose {
	case entity.SessionIssuancePasswordLogin:
		if userID == nil || *userID == uuid.Nil || preSessionID == nil || *preSessionID == uuid.Nil {
			return "", fmt.Errorf("%s: invalid password-login scope", issuanceReceiptRepoName)
		}
		return userID.String() + ":" + preSessionID.String(), nil
	case entity.SessionIssuancePasswordRegistration,
		entity.SessionIssuanceOAuthLogin,
		entity.SessionIssuanceOAuthRegistration:
		if requestID == nil || *requestID == uuid.Nil {
			return "", fmt.Errorf("%s: invalid external issuance scope", issuanceReceiptRepoName)
		}
		return requestID.String(), nil
	default:
		return "", fmt.Errorf("%s: invalid purpose", issuanceReceiptRepoName)
	}
}

func issuanceReceiptEntity(record *generate.CommandReceipt) (*entity.SessionIssuanceReceipt, error) {
	if record == nil || record.ID == uuid.Nil || record.IdempotencyKey == uuid.Nil ||
		record.ExpiresAt == nil || record.ResponseCiphertext == nil || record.EncryptionKeyID == nil {
		return nil, fmt.Errorf("%s: invalid stored receipt shape", issuanceReceiptRepoName)
	}
	var metadata issuanceReceiptMetadata
	if err := json.Unmarshal([]byte(record.ResultMetadata), &metadata); err != nil {
		return nil, err
	}
	if metadata.SessionID == uuid.Nil || metadata.RefreshTokenID == uuid.Nil || metadata.Purpose == "" {
		return nil, fmt.Errorf("%s: invalid stored receipt metadata", issuanceReceiptRepoName)
	}
	result := &entity.SessionIssuanceReceipt{
		ID: record.ID, Purpose: metadata.Purpose,
		RequestOrTicketID: copyUUIDPointer(metadata.RequestOrTicketID),
		UserID:            copyUUIDPointer(metadata.UserID), PreSessionID: copyUUIDPointer(metadata.PreSessionID),
		FingerprintKeyID: copyStringPointer(record.FingerprintKeyID),
		IdempotencyKey:   record.IdempotencyKey, SessionID: metadata.SessionID,
		RefreshTokenID: metadata.RefreshTokenID, TraitOfferID: copyUUIDPointer(metadata.TraitOfferID),
		OfferChecksum:      append([]byte(nil), metadata.OfferChecksum...),
		RecoveryCiphertext: append([]byte(nil), (*record.ResponseCiphertext)...),
		KeyID:              *record.EncryptionKeyID, ExpiresAt: record.ExpiresAt.UTC(),
		RecoveredAt: utcTimePointer(record.RecoveredAt), ErasedAt: utcTimePointer(record.ErasedAt),
		CreatedAt: record.CreatedAt.UTC(), UpdatedAt: record.UpdatedAt.UTC(),
	}
	if record.RequestFingerprint != nil {
		result.RequestFingerprint = append([]byte(nil), (*record.RequestFingerprint)...)
	}
	return result, nil
}

var _ ports.SessionIssuanceReceiptRepository = (*SessionIssuanceReceiptRepository)(nil)
