package db

import (
	"github.com/huynhanx03/judgify/internal/ent/generate"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
)

func ToAttributeDefinitionEntity(record *generate.AttributeDefinition) *entity.AttributeDefinition {
	if record == nil {
		return nil
	}
	return &entity.AttributeDefinition{
		ID:           record.ID,
		Kind:         string(record.Kind),
		Required:     record.Required,
		StatusID:     record.StatusID,
		Version:      record.Version,
		DataType:     entity.AttributeValueType(record.DataType),
		Label:        record.Label,
		Description:  record.Description,
		Visibility:   entity.AttributeVisibility(record.Visibility),
		UserEditable: record.UserEditable,
		DisplayOrder: record.DisplayOrder,
		Validation:   append([]byte(nil), record.Validation...),
		CreatedAt:    record.CreatedAt,
		UpdatedAt:    record.UpdatedAt,
	}
}
