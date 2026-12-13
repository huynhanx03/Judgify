package http

import (
	"fmt"

	"github.com/google/uuid"
	d "github.com/huynhanx03/go-common/pkg/dto"
	contract "github.com/huynhanx03/judgify/internal/identity/contract"
)

func parseAttributeDefinitionID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("invalid attribute definition id")
	}
	return id, nil
}

func toCreateAttributeDefinitionRequest(value *createAttributeDefinitionRequest) (*contract.CreateAttributeDefinitionRequest, error) {
	if value == nil {
		return nil, nil
	}
	commandID, err := parseAttributeDefinitionID(value.CommandID)
	if err != nil {
		return nil, err
	}
	return &contract.CreateAttributeDefinitionRequest{
		CommandID: commandID, Reason: value.Reason,
		DataType: value.DataType, Label: value.Label, Description: value.Description,
		Visibility: value.Visibility, UserEditable: value.UserEditable,
		DisplayOrder: value.DisplayOrder, Required: value.Required,
		Validation: append([]byte(nil), value.Validation...),
	}, nil
}

func toUpdateAttributeDefinitionRequest(value *updateAttributeDefinitionRequest) (*contract.UpdateAttributeDefinitionRequest, error) {
	if value == nil {
		return nil, nil
	}
	id, err := parseAttributeDefinitionID(value.ID)
	if err != nil {
		return nil, err
	}
	commandID, err := parseAttributeDefinitionID(value.CommandID)
	if err != nil {
		return nil, err
	}
	return &contract.UpdateAttributeDefinitionRequest{
		ID: id, CommandID: commandID, ExpectedVersion: value.ExpectedVersion,
		Reason: value.Reason, DataType: value.DataType, Label: value.Label,
		Description: value.Description, Visibility: value.Visibility,
		UserEditable: value.UserEditable, DisplayOrder: value.DisplayOrder,
		Required:   value.Required,
		Validation: append([]byte(nil), value.Validation...),
	}, nil
}

func toArchiveAttributeDefinitionRequest(value *archiveAttributeDefinitionRequest) (uuid.UUID, uuid.UUID, int64, string, error) {
	if value == nil {
		return uuid.Nil, uuid.Nil, 0, "", fmt.Errorf("archive command is required")
	}
	id, err := parseAttributeDefinitionID(value.ID)
	if err != nil {
		return uuid.Nil, uuid.Nil, 0, "", err
	}
	commandID, err := parseAttributeDefinitionID(value.CommandID)
	if err != nil {
		return uuid.Nil, uuid.Nil, 0, "", err
	}
	return id, commandID, value.ExpectedVersion, value.Reason, nil
}

func toGetAttributeDefinitionRequest(value *getAttributeDefinitionRequest) (*contract.GetAttributeDefinitionRequest, error) {
	if value == nil {
		return nil, nil
	}
	id, err := parseAttributeDefinitionID(value.ID)
	if err != nil {
		return nil, err
	}
	return &contract.GetAttributeDefinitionRequest{ID: id}, nil
}

func toAttributeDefinitionResponse(value *contract.AttributeDefinitionResponse) *attributeDefinitionResponse {
	if value == nil {
		return nil
	}
	return &attributeDefinitionResponse{
		ID: value.ID.String(), Kind: value.Kind,
		Required: value.Required, StatusID: value.StatusID,
		Version: value.Version, DataType: value.DataType, Label: value.Label,
		Description: value.Description, Visibility: value.Visibility,
		UserEditable: value.UserEditable, DisplayOrder: value.DisplayOrder,
		Validation: append([]byte(nil), value.Validation...),
		CreatedAt:  value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}

func toAttributeDefinitionPage(value *d.Paginated[*contract.AttributeDefinitionResponse]) *d.Paginated[*attributeDefinitionResponse] {
	return d.MapPaginated(value, toAttributeDefinitionResponse)
}
