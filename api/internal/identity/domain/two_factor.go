package domain

import (
	"time"

	"github.com/google/uuid"
)

// MFAChallenge is a short-lived proof bound to one pre-authentication command.
type MFAChallenge struct {
	ID                   uuid.UUID
	UserID               uuid.UUID
	CredentialID         uuid.UUID
	CredentialGeneration uint64
	UserSecurityVersion  uint64
	Purpose              SessionIssuancePurpose
	RequestOrTicketID    *uuid.UUID
	PreSessionID         uuid.UUID
	IdempotencyKey       uuid.UUID
	RequestFingerprint   []byte `json:"-"`
	UserAgent            string
	IPHash               []byte `json:"-"`
	ExpiresAt            time.Time
	ConsumedAt           *time.Time
}
