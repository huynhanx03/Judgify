package http

import (
	"encoding/json"
	"time"
)

type createAttributeDefinitionRequest struct {
	CommandID    string          `json:"command_id" validate:"required,uuid"`
	Reason       string          `json:"reason" validate:"required,min=3,max=500"`
	DataType     string          `json:"data_type" validate:"required,oneof=string number boolean date"`
	Label        string          `json:"label" validate:"required,min=2,max=128"`
	Description  string          `json:"description" validate:"max=1024"`
	Visibility   string          `json:"visibility" validate:"required,oneof=public private admin"`
	UserEditable bool            `json:"user_editable"`
	DisplayOrder int             `json:"display_order" validate:"gte=0,lte=10000"`
	Required     bool            `json:"required"`
	Validation   json.RawMessage `json:"validation" validate:"required"`
}

type updateAttributeDefinitionRequest struct {
	ID              string          `uri:"id" validate:"required,uuid"`
	CommandID       string          `json:"command_id" validate:"required,uuid"`
	ExpectedVersion int64           `json:"expected_version" validate:"required,gt=0"`
	Reason          string          `json:"reason" validate:"required,min=3,max=500"`
	DataType        *string         `json:"data_type" validate:"omitempty,oneof=string number boolean date"`
	Label           *string         `json:"label" validate:"omitempty,min=2,max=128"`
	Description     *string         `json:"description" validate:"omitempty,max=1024"`
	Visibility      *string         `json:"visibility" validate:"omitempty,oneof=public private admin"`
	UserEditable    *bool           `json:"user_editable"`
	DisplayOrder    *int            `json:"display_order" validate:"omitempty,gte=0,lte=10000"`
	Required        *bool           `json:"required"`
	Validation      json.RawMessage `json:"validation,omitempty"`
}

type archiveAttributeDefinitionRequest struct {
	ID              string `uri:"id" validate:"required,uuid"`
	CommandID       string `json:"command_id" validate:"required,uuid"`
	ExpectedVersion int64  `json:"expected_version" validate:"required,gt=0"`
	Reason          string `json:"reason" validate:"required,min=3,max=500"`
}

type getAttributeDefinitionRequest struct {
	ID string `uri:"id" validate:"required,uuid"`
}

type attributeDefinitionResponse struct {
	ID           string          `json:"id"`
	Kind         string          `json:"kind"`
	Required     bool            `json:"required"`
	StatusID     int             `json:"status_id"`
	Version      int64           `json:"version"`
	DataType     string          `json:"data_type"`
	Label        string          `json:"label"`
	Description  string          `json:"description,omitempty"`
	Visibility   string          `json:"visibility"`
	UserEditable bool            `json:"user_editable"`
	DisplayOrder int             `json:"display_order"`
	Validation   json.RawMessage `json:"validation"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}
