package domain

import (
	"time"

	"github.com/google/uuid"
)

type PasswordResetProofFormat string

const (
	PasswordResetProofFormatLink      PasswordResetProofFormat = "link"
	PasswordResetProofFormatEmailCode PasswordResetProofFormat = "email_code"
)

// PasswordResetIntent is the minimum locked state required to consume one
// opaque reset credential. Raw credentials and recovery addresses never enter
// this entity.
type PasswordResetIntent struct {
	ID                  uuid.UUID
	UserID              uuid.UUID
	ContactID           uuid.UUID
	ContactVersion      uint64
	UserSecurityVersion uint64
	ProofFormat         PasswordResetProofFormat
	Token               KeyedTokenHash
	ExpiresAt           time.Time
}
