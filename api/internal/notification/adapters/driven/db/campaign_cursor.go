package db

import (
	"encoding/base64"
	"encoding/binary"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/ports"
)

const campaignCursorBytes = 24
const campaignInteractionCursorBytes = 25

func EncodeCampaignCursor(value ports.CampaignCursor) (string, error) {
	if value.CreatedAt.IsZero() || value.ID == uuid.Nil {
		return "", ports.ErrInvalidCursor
	}
	encoded := make([]byte, campaignCursorBytes)
	binary.BigEndian.PutUint64(encoded[:8], uint64(value.CreatedAt.UTC().UnixNano()))
	copy(encoded[8:], value.ID[:])
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func DecodeCampaignCursor(value string) (ports.CampaignCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != campaignCursorBytes {
		return ports.CampaignCursor{}, ports.ErrInvalidCursor
	}
	var id uuid.UUID
	copy(id[:], decoded[8:])
	createdAt := time.Unix(0, int64(binary.BigEndian.Uint64(decoded[:8]))).UTC()
	if createdAt.IsZero() || id == uuid.Nil {
		return ports.CampaignCursor{}, ports.ErrInvalidCursor
	}
	return ports.CampaignCursor{CreatedAt: createdAt, ID: id}, nil
}

func EncodeCampaignInteractionCursor(value ports.CampaignInteractionCursor) (string, error) {
	if value.OccurredAt.IsZero() || value.UserID == uuid.Nil || value.Type < 0 || value.Type > 1 {
		return "", ports.ErrInvalidCursor
	}
	encoded := make([]byte, campaignInteractionCursorBytes)
	binary.BigEndian.PutUint64(encoded[:8], uint64(value.OccurredAt.UTC().UnixNano()))
	copy(encoded[8:24], value.UserID[:])
	encoded[24] = byte(value.Type)
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func DecodeCampaignInteractionCursor(value string) (ports.CampaignInteractionCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != campaignInteractionCursorBytes || decoded[24] > 1 {
		return ports.CampaignInteractionCursor{}, ports.ErrInvalidCursor
	}
	var userID uuid.UUID
	copy(userID[:], decoded[8:24])
	occurredAt := time.Unix(0, int64(binary.BigEndian.Uint64(decoded[:8]))).UTC()
	if occurredAt.IsZero() || userID == uuid.Nil {
		return ports.CampaignInteractionCursor{}, ports.ErrInvalidCursor
	}
	return ports.CampaignInteractionCursor{OccurredAt: occurredAt, UserID: userID, Type: int8(decoded[24])}, nil
}
