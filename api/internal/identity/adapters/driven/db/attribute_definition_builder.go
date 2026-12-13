package db

import (
	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	generatedattribute "github.com/huynhanx03/judgify/internal/ent/generate/attributedefinition"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
)

func BuildCreateAttributeDefinition(
	client *generate.Client,
	definition *entity.AttributeDefinition,
) *generate.AttributeDefinitionCreate {
	statusID := definition.StatusID
	if statusID == 0 {
		statusID = constant.AttributeStatusActiveID
	}
	builder := client.AttributeDefinition.Create().
		SetKind(generatedattribute.Kind(definition.Kind)).
		SetRequired(definition.Required).
		SetStatusID(statusID).
		SetDataType(generatedattribute.DataType(definition.DataType)).
		SetLabel(definition.Label).
		SetDescription(definition.Description).
		SetVisibility(generatedattribute.Visibility(definition.Visibility)).
		SetUserEditable(definition.UserEditable).
		SetDisplayOrder(definition.DisplayOrder).
		SetValidation(append([]byte(nil), definition.Validation...)).
		SetVersion(definition.Version)
	if definition.ID != uuid.Nil {
		builder.SetID(definition.ID)
	}
	return builder
}
