package http

import (
	"encoding/json"
	"time"
)

type profileSchemaFieldResponse struct {
	DefinitionID string          `json:"definition_id"`
	DataType     string          `json:"data_type"`
	Label        string          `json:"label"`
	Description  string          `json:"description"`
	Visibility   string          `json:"visibility"`
	UserEditable bool            `json:"user_editable"`
	DisplayOrder int             `json:"display_order"`
	Validation   json.RawMessage `json:"validation"`
}

type profileSchemaResponse struct {
	Checksum   string                       `json:"checksum"`
	Fields     []profileSchemaFieldResponse `json:"fields"`
	ServerTime time.Time                    `json:"server_time"`
}
