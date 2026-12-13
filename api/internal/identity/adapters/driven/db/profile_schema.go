package db

import (
	"context"

	"github.com/google/uuid"
	commonent "github.com/huynhanx03/go-common/pkg/database/ent"

	"github.com/huynhanx03/judgify/internal/constant"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate/attributedefinition"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const profileSchemaRepoName = "Profile Schema"

type ProfileSchemaRepository struct{ client *dbent.EntClient }

func NewProfileSchemaRepository(client *dbent.EntClient) *ProfileSchemaRepository {
	return &ProfileSchemaRepository{client: client}
}

var _ ports.ProfileSchemaRepository = (*ProfileSchemaRepository)(nil)

func (repository *ProfileSchemaRepository) FindRequired(
	ctx context.Context,
) ([]*entity.AttributeDefinition, error) {
	if repository == nil || repository.client == nil || ctx == nil || ctx.Err() != nil {
		return nil, ports.ErrProfileSchemaUnavailable
	}
	records, err := repository.client.DB(ctx).AttributeDefinition.Query().
		Where(
			attributedefinition.StatusIDEQ(constant.AttributeStatusActiveID),
			attributedefinition.Required(true),
		).
		Order(attributedefinition.ByDisplayOrder(), attributedefinition.ByID()).
		Limit(129).
		All(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, profileSchemaRepoName)
	}
	if len(records) == 0 || len(records) > 128 {
		return nil, ports.ErrProfileSchemaUnavailable
	}
	result := make([]*entity.AttributeDefinition, 0, len(records))
	for _, record := range records {
		definition := ToAttributeDefinitionEntity(record)
		if definition == nil || definition.ID == uuid.Nil {
			return nil, ports.ErrProfileSchemaUnavailable
		}
		result = append(result, definition)
	}
	return result, nil
}
