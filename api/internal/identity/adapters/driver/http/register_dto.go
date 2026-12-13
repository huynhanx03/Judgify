package http

import (
	"encoding/json"

	"github.com/google/uuid"
)

type registerProfileValueRequest struct {
	DefinitionID uuid.UUID       `json:"definition_id" validate:"required"`
	Value        json.RawMessage `json:"value" validate:"required"`
}
type registerRequest struct {
	Username              string                        `json:"username" validate:"required,min=3,max=50,alphanum"`
	Password              string                        `json:"password" validate:"required,min=8,max=256"`
	ProfileSchemaChecksum string                        `json:"profile_schema_checksum" validate:"required,len=64,hexadecimal"`
	ProfileValues         []registerProfileValueRequest `json:"profile_values" validate:"required,min=1,max=128,dive"`
	PreSessionID          uuid.UUID
	IdempotencyKey        uuid.UUID
	UserAgent             string
	IPHash                []byte
}
