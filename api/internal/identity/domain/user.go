package domain

import (
	"github.com/google/uuid"
	"time"
)

// User represents a user in the Identity service.
type User struct {
	ID              uuid.UUID          `json:"id"`
	Username        string             `json:"username"`
	SecurityStatus  UserSecurityStatus `json:"status"`
	SecurityVersion uint64             `json:"-"`
	ProfilePublic   bool               `json:"profile_public"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}
