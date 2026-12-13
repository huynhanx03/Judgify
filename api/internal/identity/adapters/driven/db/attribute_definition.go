package db

import (
	"context"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	d "github.com/huynhanx03/go-common/pkg/dto"

	"github.com/huynhanx03/judgify/internal/constant"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/attributedefinition"
	"github.com/huynhanx03/judgify/internal/ent/generate/userattributevalue"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const attrDefRepoName = "Attribute Definition"

type AttributeDefinitionRepository struct{ client *dbent.EntClient }

func NewAttributeDefinitionRepository(client *dbent.EntClient) ports.AttributeDefinitionRepository {
	return &AttributeDefinitionRepository{client: client}
}

func (repository *AttributeDefinitionRepository) Get(
	ctx context.Context,
	id uuid.UUID,
) (*entity.AttributeDefinition, error) {
	record, err := repository.client.DB(ctx).AttributeDefinition.Query().
		Where(attributedefinition.ID(id)).
		Only(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, attrDefRepoName)
	}
	return ToAttributeDefinitionEntity(record), nil
}

func (repository *AttributeDefinitionRepository) FindAll(
	ctx context.Context,
) ([]*entity.AttributeDefinition, error) {
	records, err := repository.client.DB(ctx).AttributeDefinition.Query().
		Order(attributedefinition.ByDisplayOrder(), attributedefinition.ByLabel(), attributedefinition.ByID()).
		All(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, attrDefRepoName)
	}
	result := make([]*entity.AttributeDefinition, len(records))
	for index, record := range records {
		result[index] = ToAttributeDefinitionEntity(record)
	}
	return result, nil
}

func (repository *AttributeDefinitionRepository) Find(
	ctx context.Context,
	options *d.QueryOptions,
) (*d.Paginated[*entity.AttributeDefinition], error) {
	query := repository.client.DB(ctx).AttributeDefinition.Query()
	query.Where(func(selector *sql.Selector) {
		commonent.ApplyQueryFilters(options, selector, attributeDefinitionQueryColumns...)
	})
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, attrDefRepoName)
	}
	query.Where(func(selector *sql.Selector) {
		commonent.ApplyQueryWindow(options, selector, attributeDefinitionQueryColumns...)
	})
	records, err := query.All(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, attrDefRepoName)
	}
	result := make([]*entity.AttributeDefinition, len(records))
	for index, record := range records {
		result[index] = ToAttributeDefinitionEntity(record)
	}
	paginationOptions := &d.PaginationOptions{}
	if options != nil && options.Pagination != nil {
		paginationOptions = options.Pagination
	} else {
		paginationOptions.SetDefaults()
	}
	return &d.Paginated[*entity.AttributeDefinition]{
		Records:    &result,
		Pagination: d.CalculatePagination(paginationOptions.Page, paginationOptions.PageSize, int64(total)),
	}, nil
}

func (repository *AttributeDefinitionRepository) Create(
	ctx context.Context,
	definition *entity.AttributeDefinition,
) error {
	record, err := BuildCreateAttributeDefinition(repository.client.DB(ctx), definition).Save(ctx)
	if err != nil {
		return commonent.MapEntError(err, attrDefRepoName)
	}
	if created := ToAttributeDefinitionEntity(record); created != nil {
		*definition = *created
	}
	return nil
}

func (repository *AttributeDefinitionRepository) Update(
	ctx context.Context,
	definition *entity.AttributeDefinition,
	expectedVersion int64,
) error {
	if definition == nil || definition.ID == uuid.Nil || expectedVersion < 1 {
		return ports.ErrAttributeDefinitionVersionConflict
	}
	record, err := repository.client.DB(ctx).AttributeDefinition.UpdateOneID(definition.ID).
		Where(attributedefinition.StatusIDEQ(constant.AttributeStatusActiveID)).
		SetRequired(definition.Required).
		SetStatusID(definition.StatusID).
		SetDataType(attributedefinition.DataType(definition.DataType)).
		SetLabel(definition.Label).
		SetDescription(definition.Description).
		SetVisibility(attributedefinition.Visibility(definition.Visibility)).
		SetUserEditable(definition.UserEditable).
		SetDisplayOrder(definition.DisplayOrder).
		SetValidation(append([]byte(nil), definition.Validation...)).
		Save(commonent.WithExpectedVersion(ctx, expectedVersion))
	if err != nil {
		if generate.IsNotFound(err) {
			return ports.ErrAttributeDefinitionVersionConflict
		}
		return commonent.MapEntError(err, attrDefRepoName)
	}
	*definition = *ToAttributeDefinitionEntity(record)
	return nil
}

func (repository *AttributeDefinitionRepository) Archive(
	ctx context.Context,
	definitionID uuid.UUID,
	expectedVersion int64,
) (*entity.AttributeDefinition, error) {
	if definitionID == uuid.Nil || expectedVersion < 1 {
		return nil, ports.ErrAttributeDefinitionVersionConflict
	}
	record, err := repository.client.DB(ctx).AttributeDefinition.UpdateOneID(definitionID).
		Where(
			attributedefinition.StatusIDEQ(constant.AttributeStatusActiveID),
			attributedefinition.KindEQ(attributedefinition.KindCustom),
		).
		SetStatusID(constant.AttributeStatusArchivedID).
		Save(commonent.WithExpectedVersion(ctx, expectedVersion))
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrAttributeDefinitionVersionConflict
		}
		return nil, commonent.MapEntError(err, attrDefRepoName)
	}
	return ToAttributeDefinitionEntity(record), nil
}

func (repository *AttributeDefinitionRepository) CountValues(
	ctx context.Context,
	definitionID uuid.UUID,
) (int64, error) {
	if definitionID == uuid.Nil {
		return 0, ports.ErrAttributeDefinitionVersionConflict
	}
	count, err := repository.client.DB(ctx).UserAttributeValue.Query().
		Where(userattributevalue.AttributeID(definitionID)).
		Count(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, "User Attribute Value")
	}
	return int64(count), nil
}

func (repository *AttributeDefinitionRepository) LoadCommandReceipt(
	ctx context.Context,
	commandID uuid.UUID,
) (ports.AttributeCommandReceipt, bool, error) {
	if commandID == uuid.Nil {
		return ports.AttributeCommandReceipt{}, false, ports.ErrAttributeDefinitionVersionConflict
	}
	record, err := repository.client.GetOutboxEvent(ctx, commandID)
	if generate.IsNotFound(err) {
		return ports.AttributeCommandReceipt{}, false, nil
	}
	if err != nil {
		return ports.AttributeCommandReceipt{}, false, commonent.MapEntError(err, attrDefRepoName+" Command")
	}
	if record == nil {
		return ports.AttributeCommandReceipt{}, false, ports.ErrAttributeDefinitionVersionConflict
	}
	return ports.AttributeCommandReceipt{
		EventID: record.ID, EventType: record.EventType, AggregateID: record.AggregateID,
		AggregateVersion: record.AggregateVersion, Payload: append([]byte(nil), record.Payload...),
		OccurredAt: record.OccurredAt.UTC(),
	}, true, nil
}
