package db

import (
	"bytes"
	"context"
	stdsql "database/sql"

	"github.com/google/uuid"
	commonent "github.com/huynhanx03/go-common/pkg/database/ent"

	identityconstant "github.com/huynhanx03/judgify/internal/constant"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/attributedefinition"
	"github.com/huynhanx03/judgify/internal/ent/generate/userattributevalue"
	"github.com/huynhanx03/judgify/internal/identity/attributevalue"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	userAttrValueRepoName      = "User Attribute Value"
	userAttributeValueLockSeed = 7415201
	maximumProfileAttributes   = 256
)

type UserAttributeValueRepository struct{ client *dbent.EntClient }

var _ ports.UserAttributeValueRepository = (*UserAttributeValueRepository)(nil)

func NewUserAttributeValueRepository(client *dbent.EntClient) ports.UserAttributeValueRepository {
	return &UserAttributeValueRepository{client: client}
}

func (repository *UserAttributeValueRepository) FindActiveProfileAttributes(
	ctx context.Context,
	userID uuid.UUID,
) ([]ports.ActiveProfileAttributeValue, error) {
	if repository == nil || repository.client == nil || ctx == nil || userID == uuid.Nil {
		return nil, ports.ErrInvalidUserAttributeValue
	}
	rows, err := repository.client.DB(ctx).UserAttributeValue.QueryContext(ctx, `
		SELECT definition.id, definition.version,
	       definition.kind, definition.required,
		       definition.data_type, definition.label, COALESCE(definition.description, ''),
	       definition.visibility, definition.user_editable, definition.display_order,
	       definition.validation,
	       profile_value.id, profile_value."value", profile_value.version
		FROM attribute_definitions AS definition
		LEFT JOIN user_attribute_values AS profile_value
		  ON profile_value.user_id = $1
		 AND profile_value.attribute_id = definition.id
		 AND profile_value.deleted_at IS NULL
		WHERE definition.deleted_at IS NULL
		  AND definition.status_id = $2
		  AND definition.visibility <> 'admin'
		ORDER BY definition.display_order, definition.id
		LIMIT 257`, userID, identityconstant.AttributeStatusActiveID)
	if err != nil {
		return nil, commonent.MapEntError(err, userAttrValueRepoName)
	}
	defer func() { _ = rows.Close() }()

	result := make([]ports.ActiveProfileAttributeValue, 0)
	for rows.Next() {
		var valueID uuid.NullUUID
		var canonical []byte
		var valueVersion stdsql.NullInt64
		attribute := ports.ActiveProfileAttributeValue{}
		if err := rows.Scan(
			&attribute.DefinitionID,
			&attribute.DefinitionVersion,
			&attribute.Kind,
			&attribute.Required,
			&attribute.DataType,
			&attribute.Label,
			&attribute.Description,
			&attribute.Visibility,
			&attribute.UserEditable,
			&attribute.DisplayOrder,
			&attribute.Validation,
			&valueID,
			&canonical,
			&valueVersion,
		); err != nil {
			return nil, commonent.MapEntError(err, userAttrValueRepoName)
		}
		attribute.HasValue = valueID.Valid
		if attribute.HasValue {
			if valueID.UUID == uuid.Nil || valueID.UUID.Version() != 7 ||
				!valueVersion.Valid || valueVersion.Int64 < 1 || len(canonical) == 0 {
				return nil, ports.ErrInvalidUserAttributeValue
			}
			attribute.Value = append([]byte(nil), canonical...)
			attribute.ValueVersion = valueVersion.Int64
		} else if valueVersion.Valid || len(canonical) != 0 {
			return nil, ports.ErrInvalidUserAttributeValue
		}
		if attribute.DefinitionID == uuid.Nil || attribute.DefinitionVersion < 1 ||
			attribute.Visibility == entity.AttributeVisibilityAdmin ||
			attributevalue.ValidateDefinition(activeProfileDefinition(attribute)) != nil {
			return nil, ports.ErrInvalidUserAttributeValue
		}
		if attribute.HasValue {
			definition := activeProfileDefinition(attribute)
			value, validationErr := attributevalue.Canonicalize(attribute.Value, definition)
			if validationErr != nil || !bytes.Equal(value, attribute.Value) {
				return nil, ports.ErrInvalidUserAttributeValue
			}
		}
		result = append(result, attribute)
		if len(result) > maximumProfileAttributes {
			return nil, ports.ErrInvalidUserAttributeValue
		}
	}
	if err := rows.Err(); err != nil {
		return nil, commonent.MapEntError(err, userAttrValueRepoName)
	}
	return result, nil
}

func (repository *UserAttributeValueRepository) ApplyActiveMutation(
	ctx context.Context,
	mutation ports.UserAttributeValueMutation,
) (*entity.UserAttributeValue, error) {
	if repository == nil || repository.client == nil || ctx == nil || ctx.Err() != nil ||
		mutation.UserID == uuid.Nil || mutation.DefinitionID == uuid.Nil ||
		mutation.ExpectedDefinitionVersion < 1 || mutation.ExpectedValueVersion < 0 ||
		mutation.Unset == (len(mutation.Value) > 0) {
		return nil, ports.ErrInvalidUserAttributeValue
	}
	client := repository.client.DB(ctx)
	definitionRecord, err := client.AttributeDefinition.Query().Where(
		attributedefinition.ID(mutation.DefinitionID),
		attributedefinition.StatusIDEQ(identityconstant.AttributeStatusActiveID),
	).ForShare().Only(ctx)
	if err != nil || definitionRecord == nil {
		if generate.IsNotFound(err) || definitionRecord == nil {
			return nil, ports.ErrUserAttributeDefinitionConflict
		}
		return nil, commonent.MapEntError(err, userAttrValueRepoName)
	}
	definition := ToAttributeDefinitionEntity(definitionRecord)
	if definition == nil || definition.Version != mutation.ExpectedDefinitionVersion {
		return nil, ports.ErrUserAttributeDefinitionConflict
	}
	if _, err := client.UserAttributeValue.ExecContext(
		ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, $2))`,
		mutation.UserID.String()+":"+mutation.DefinitionID.String(),
		userAttributeValueLockSeed,
	); err != nil {
		return nil, commonent.MapEntError(err, userAttrValueRepoName)
	}

	current, err := client.UserAttributeValue.Query().Where(
		userattributevalue.UserID(mutation.UserID),
		userattributevalue.AttributeID(mutation.DefinitionID),
		userattributevalue.DeletedAtIsNil(),
	).ForUpdate().Only(ctx)
	missing := generate.IsNotFound(err)
	if err != nil && !missing {
		return nil, commonent.MapEntError(err, userAttrValueRepoName)
	}
	if missing && mutation.ExpectedValueVersion != 0 ||
		!missing && (current == nil || mutation.ExpectedValueVersion < 1 || current.Version != mutation.ExpectedValueVersion) {
		return nil, ports.ErrUserAttributeValueConflict
	}
	if mutation.Unset {
		if missing {
			return nil, nil
		}
		if err := client.UserAttributeValue.DeleteOneID(current.ID).Where(
			userattributevalue.Version(current.Version),
			userattributevalue.DeletedAtIsNil(),
		).Exec(ctx); err != nil {
			if generate.IsNotFound(err) {
				return nil, ports.ErrUserAttributeValueConflict
			}
			return nil, commonent.MapEntError(err, userAttrValueRepoName)
		}
		return nil, nil
	}

	canonical, err := attributevalue.Canonicalize(mutation.Value, *definition)
	if err != nil || !bytes.Equal(canonical, mutation.Value) {
		return nil, attributevalue.ErrInvalidValue
	}
	if !missing && bytes.Equal(current.Value, canonical) {
		return ToUserAttributeValueEntity(current), nil
	}
	if missing {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, ports.ErrUserAttributeValueWriterUnavailable
		}
		created, err := client.UserAttributeValue.Create().
			SetID(id).
			SetUserID(mutation.UserID).
			SetAttributeID(mutation.DefinitionID).
			SetValue(canonical).
			SetVersion(1).
			Save(ctx)
		if err != nil {
			return nil, commonent.MapEntError(err, userAttrValueRepoName)
		}
		return ToUserAttributeValueEntity(created), nil
	}
	updated, err := client.UserAttributeValue.UpdateOneID(current.ID).
		Where(userattributevalue.DeletedAtIsNil()).
		SetValue(canonical).
		Save(commonent.WithExpectedVersion(ctx, current.Version))
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrUserAttributeValueConflict
		}
		return nil, commonent.MapEntError(err, userAttrValueRepoName)
	}
	return ToUserAttributeValueEntity(updated), nil
}

func activeProfileDefinition(attribute ports.ActiveProfileAttributeValue) entity.AttributeDefinition {
	return entity.AttributeDefinition{
		ID:           attribute.DefinitionID,
		Kind:         attribute.Kind,
		Required:     attribute.Required,
		StatusID:     identityconstant.AttributeStatusActiveID,
		Version:      attribute.DefinitionVersion,
		DataType:     attribute.DataType,
		Label:        attribute.Label,
		Description:  attribute.Description,
		Visibility:   attribute.Visibility,
		UserEditable: attribute.UserEditable,
		DisplayOrder: attribute.DisplayOrder,
		Validation:   append([]byte(nil), attribute.Validation...),
	}
}
