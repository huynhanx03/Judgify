package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// UserAttributeValue represents the value of a user attribute.
type UserAttributeValue struct {
	ID          uuid.UUID            `json:"id"`
	UserID      uuid.UUID            `json:"user_id"`
	AttributeID uuid.UUID            `json:"attribute_id"`
	Value       json.RawMessage      `json:"value,omitempty"`
	Version     int64                `json:"version"`
	Definition  *AttributeDefinition `json:"definition,omitempty"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
}
