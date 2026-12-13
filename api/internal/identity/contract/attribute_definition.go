package contract

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type CreateAttributeDefinitionRequest struct {
	CommandID    uuid.UUID
	Reason       string
	DataType     string
	Label        string
	Description  string
	Visibility   string
	UserEditable bool
	DisplayOrder int
	Required     bool
	Validation   json.RawMessage
}

type UpdateAttributeDefinitionRequest struct {
	ID              uuid.UUID
	CommandID       uuid.UUID
	ExpectedVersion int64
	Reason          string
	DataType        *string
	Label           *string
	Description     *string
	Visibility      *string
	UserEditable    *bool
	DisplayOrder    *int
	Required        *bool
	Validation      json.RawMessage
}

type GetAttributeDefinitionRequest struct{ ID uuid.UUID }

type AttributeDefinitionResponse struct {
	ID           uuid.UUID
	Kind         string
	Required     bool
	StatusID     int
	Version      int64
	DataType     string
	Label        string
	Description  string
	Visibility   string
	UserEditable bool
	DisplayOrder int
	Validation   json.RawMessage
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
