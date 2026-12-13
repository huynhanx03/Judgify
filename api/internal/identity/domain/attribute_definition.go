package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// AttributeDefinition represents the definition of a user attribute.
type AttributeDefinition struct {
	ID           uuid.UUID           `json:"id"`
	Kind         string              `json:"kind"`
	Required     bool                `json:"required"`
	StatusID     int                 `json:"status_id"`
	Version      int64               `json:"version"`
	DataType     AttributeValueType  `json:"data_type"`
	Label        string              `json:"label"`
	Description  string              `json:"description,omitempty"`
	Visibility   AttributeVisibility `json:"visibility"`
	UserEditable bool                `json:"user_editable"`
	DisplayOrder int                 `json:"display_order"`
	Validation   json.RawMessage     `json:"validation"`
	CreatedAt    time.Time           `json:"created_at"`
	UpdatedAt    time.Time           `json:"updated_at"`
}
