package contract

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// ProfileValueInput binds a value to the current global definition returned
// by the schema endpoint. Value must contain one JSON scalar.
type ProfileValueInput struct {
	DefinitionID uuid.UUID
	Value        json.RawMessage
}

// ProfileSchemaEvidence is echoed by account-creation commands. The service
// reloads current definitions and rejects a stale checksum.
type ProfileSchemaEvidence struct {
	ProfileSchemaChecksum string
	ProfileValues         []ProfileValueInput
}

type ProfileSchemaField struct {
	DefinitionID uuid.UUID
	DataType     string
	Label        string
	Description  string
	Visibility   string
	UserEditable bool
	DisplayOrder int
	Validation   json.RawMessage
}

type ProfileSchemaResponse struct {
	Checksum   string
	Fields     []ProfileSchemaField
	ServerTime time.Time
}
