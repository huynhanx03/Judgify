package usecase

import (
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
)

func ToAttributeDefinitionResponse(definition *entity.AttributeDefinition) *dto.AttributeDefinitionResponse {
	if definition == nil {
		return nil
	}
	return &dto.AttributeDefinitionResponse{
		ID:           definition.ID,
		Kind:         definition.Kind,
		Required:     definition.Required,
		StatusID:     definition.StatusID,
		Version:      definition.Version,
		DataType:     string(definition.DataType),
		Label:        definition.Label,
		Description:  definition.Description,
		Visibility:   string(definition.Visibility),
		UserEditable: definition.UserEditable,
		DisplayOrder: definition.DisplayOrder,
		Validation:   append([]byte(nil), definition.Validation...),
		CreatedAt:    definition.CreatedAt,
		UpdatedAt:    definition.UpdatedAt,
	}
}
