package http

import (
	"encoding/json"
)

type updateProfileAttributesRequest struct {
	Mutations []profileAttributeMutationRequest `json:"mutations" validate:"required,min=1,max=256,dive"`
}
type profileAttributeMutationRequest struct {
	DefinitionID              string          `json:"definition_id" validate:"required"`
	ExpectedDefinitionVersion int64           `json:"expected_definition_version" validate:"required,gt=0"`
	ExpectedValueVersion      int64           `json:"expected_value_version" validate:"gte=0"`
	Value                     json.RawMessage `json:"value,omitempty"`
	Unset                     bool            `json:"unset,omitempty"`
}
type profileAttrsResponse struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	Gender    int    `json:"gender"`
	Birthday  string `json:"birthday,omitempty"`
	JoinedAt  string `json:"joined_at,omitempty"`
}
type profileAttributeValueResponse struct {
	DefinitionID      string          `json:"definition_id"`
	DefinitionVersion int64           `json:"definition_version"`
	Kind              string          `json:"kind"`
	Required          bool            `json:"required"`
	DataType          string          `json:"data_type"`
	Label             string          `json:"label"`
	Description       string          `json:"description"`
	Visibility        string          `json:"visibility"`
	UserEditable      bool            `json:"user_editable"`
	DisplayOrder      int             `json:"display_order"`
	Validation        json.RawMessage `json:"validation"`
	HasValue          bool            `json:"has_value"`
	Value             json.RawMessage `json:"value,omitempty"`
	ValueVersion      int64           `json:"value_version"`
}
type profileAttributesResponse struct {
	Profile    profileAttrsResponse            `json:"profile"`
	Attributes []profileAttributeValueResponse `json:"attributes"`
}
type userResponse struct {
	ID                    string   `json:"id"`
	Username              string   `json:"username"`
	Status                string   `json:"status"`
	Version               int64    `json:"version"`
	Roles                 []string `json:"roles"`
	AuthorizationRevision int64    `json:"authorization_revision"`
	CreatedAt             string   `json:"created_at"`
	UpdatedAt             string   `json:"updated_at"`
}
