package domain

import (
	"time"

	"github.com/google/uuid"
)

type RoleStatus string

type RoleType int8

const (
	RoleStatusActive   RoleStatus = "active"
	RoleStatusArchived RoleStatus = "archived"

	RoleTypeSystem RoleType = 1
	RoleTypeTenant RoleType = 2
	RoleTypeTeam   RoleType = 3
)

func (status RoleStatus) Valid() bool {
	return status == RoleStatusActive || status == RoleStatusArchived
}

// Role represents a role with permissions.
type Role struct {
	ID          uuid.UUID  `json:"id"`
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Type        RoleType   `json:"type"`
	Status      RoleStatus `json:"status"`
	Version     int64      `json:"version"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}
