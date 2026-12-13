package db

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	commonent "github.com/huynhanx03/go-common/pkg/database/ent"

	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/commandreceipt"
	"github.com/huynhanx03/judgify/internal/ent/generate/contentrenderartifact"
	"github.com/huynhanx03/judgify/internal/ent/generate/material"
	"github.com/huynhanx03/judgify/internal/ent/generate/materialversion"
	"github.com/huynhanx03/judgify/internal/ent/generate/tag"
	"github.com/huynhanx03/judgify/internal/material/contract"
	"github.com/huynhanx03/judgify/internal/material/domain"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	"github.com/huynhanx03/judgify/internal/ports"
)

type ProductionRepository struct {
	client *internalent.EntClient
}

func NewProductionRepository(client *internalent.EntClient) (*ProductionRepository, error) {
	if client == nil || client.Client() == nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	return &ProductionRepository{client: client}, nil
}

func (repository *ProductionRepository) Lock(ctx context.Context, id uuid.UUID) (domain.Material, error) {
	if id == uuid.Nil {
		return domain.Material{}, domain.ErrMaterialInvalidCommand
	}
	client := repository.client.DB(ctx)
	rows, err := client.Material.QueryContext(ctx, "SELECT id FROM materials WHERE id = $1 FOR UPDATE", id)
	if err != nil {
		return domain.Material{}, fmt.Errorf("lock material: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return domain.Material{}, domain.ErrMaterialNotFound
	}
	var lockedID uuid.UUID
	if err := rows.Scan(&lockedID); err != nil {
		return domain.Material{}, fmt.Errorf("read locked material: %w", err)
	}
	if err := rows.Err(); err != nil {
		return domain.Material{}, err
	}
	return repository.loadCurrent(ctx, id)
}

func (repository *ProductionRepository) Create(ctx context.Context, value domain.Material, version domain.MaterialVersion, tagIDs []uuid.UUID) error {
	if value.ID == uuid.Nil || value.TenantID == uuid.Nil || value.AuthorID == uuid.Nil || value.Version != 1 {
		return domain.ErrMaterialInvalidCommand
	}
	client := repository.client.DB(ctx)
	create := client.Material.Create().
		SetID(value.ID).
		SetTenantID(value.TenantID).
		SetAuthorID(value.AuthorID).
		SetTitle(value.Title).
		SetDescription(value.Description).
		SetContent(value.Content).
		SetDifficultyID(value.DifficultyID).
		SetStatusID(int(value.Status)).
		SetVisibility(material.Visibility(value.Visibility)).
		SetVersion(value.Version).
		SetEstimatedReadMinutes(value.EstimatedReadTime).
		SetRenderSourceID(value.RenderSourceID).
		SetRenderSourceKind(material.RenderSourceKind(value.RenderSourceKind)).
		SetSourceChecksum(value.SourceChecksum[:]).
		SetRenderArtifactID(value.RenderArtifactID).
		SetCreatedAt(value.CreatedAt).
		SetUpdatedAt(value.UpdatedAt)
	if len(tagIDs) != 0 {
		create.AddTagIDs(tagIDs...)
	}
	if _, err := create.Save(ctx); err != nil {
		return commonent.MapEntError(err, "Material")
	}
	if err := repository.createVersion(ctx, version); err != nil {
		return err
	}
	statsID, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = client.MaterialStats.Create().
		SetID(statsID).
		SetMaterialID(value.ID).
		SetViewCount(0).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("create material statistics: %w", err)
	}
	return nil
}

func (repository *ProductionRepository) Save(ctx context.Context, expectedVersion int64, value domain.Material, version domain.MaterialVersion, tagIDs []uuid.UUID) error {
	if value.ID == uuid.Nil || expectedVersion < 1 || value.Version != expectedVersion+1 {
		return domain.ErrMaterialInvalidCommand
	}
	client := repository.client.DB(ctx)
	_, err := client.Material.UpdateOneID(value.ID).
		Where(material.VersionEQ(expectedVersion)).
		SetAuthorID(value.AuthorID).
		SetTitle(value.Title).
		SetDescription(value.Description).
		SetContent(value.Content).
		SetDifficultyID(value.DifficultyID).
		SetStatusID(int(value.Status)).
		SetVisibility(material.Visibility(value.Visibility)).
		SetVersion(value.Version).
		SetEstimatedReadMinutes(value.EstimatedReadTime).
		SetRenderSourceID(value.RenderSourceID).
		SetRenderSourceKind(material.RenderSourceKind(value.RenderSourceKind)).
		SetSourceChecksum(value.SourceChecksum[:]).
		SetRenderArtifactID(value.RenderArtifactID).
		SetUpdatedAt(value.UpdatedAt).
		ClearTags().
		AddTagIDs(tagIDs...).
		Save(ctx)
	if generate.IsNotFound(err) {
		return domain.ErrMaterialConflict
	}
	if err != nil {
		return commonent.MapEntError(err, "Material")
	}
	return repository.createVersion(ctx, version)
}

func (repository *ProductionRepository) LoadVersion(ctx context.Context, materialID, versionID uuid.UUID) (domain.MaterialVersion, error) {
	if materialID == uuid.Nil || versionID == uuid.Nil {
		return domain.MaterialVersion{}, domain.ErrMaterialInvalidCommand
	}
	if _, err := repository.loadCurrent(ctx, materialID); err != nil {
		return domain.MaterialVersion{}, err
	}
	record, err := repository.client.DB(ctx).MaterialVersion.Query().Where(
		materialversion.IDEQ(versionID),
		materialversion.MaterialIDEQ(materialID),
	).Only(ctx)
	if err != nil {
		return domain.MaterialVersion{}, mapMaterialError(err)
	}
	return versionFromRecord(record)
}

func (repository *ProductionRepository) FindVersions(ctx context.Context, materialID uuid.UUID, before int64, limit int) ([]domain.MaterialVersion, error) {
	if materialID == uuid.Nil || before < 0 || limit < 1 || limit > contract.MaximumPageSize+1 {
		return nil, domain.ErrMaterialInvalidCommand
	}
	if _, err := repository.loadCurrent(ctx, materialID); err != nil {
		return nil, err
	}
	query := repository.client.DB(ctx).MaterialVersion.Query().Where(materialversion.MaterialIDEQ(materialID))
	if before > 0 {
		query.Where(materialversion.VersionLT(before))
	}
	records, err := query.Order(materialversion.ByVersion(entsql.OrderDesc())).Limit(limit).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("find material versions: %w", err)
	}
	versions := make([]domain.MaterialVersion, len(records))
	for index, record := range records {
		versions[index], err = versionFromRecord(record)
		if err != nil {
			return nil, err
		}
	}
	return versions, nil
}

func (repository *ProductionRepository) FindForPublic(ctx context.Context, query ports.SearchQuery) (ports.SearchResult, error) {
	return repository.find(ctx, query, false)
}

func (repository *ProductionRepository) FindForAdmin(ctx context.Context, query ports.SearchQuery) (ports.SearchResult, error) {
	return repository.find(ctx, query, true)
}

func (repository *ProductionRepository) find(ctx context.Context, filter ports.SearchQuery, admin bool) (ports.SearchResult, error) {
	query := repository.client.DB(ctx).Material.Query().WithDifficulty().WithAuthor().WithStats().WithTags(func(tags *generate.TagQuery) {
		tags.WithElements()
	})
	if admin {
		if filter.Status != nil {
			query.Where(material.StatusIDEQ(int(*filter.Status)))
		}
	} else {
		query.Where(material.StatusIDEQ(int(contract.StatusPublished)))
		if filter.Authenticated {
			query.Where(material.VisibilityIn(material.VisibilityPublic, material.VisibilityAuthenticated))
		} else {
			query.Where(material.VisibilityEQ(material.VisibilityPublic))
		}
	}
	if filter.Text != "" {
		query.Where(material.Or(material.TitleContainsFold(filter.Text), material.DescriptionContainsFold(filter.Text)))
	}
	if filter.DifficultyID != nil {
		query.Where(material.DifficultyIDEQ(*filter.DifficultyID))
	}
	if len(filter.TagIDs) != 0 {
		query.Where(material.HasTagsWith(tag.IDIn(filter.TagIDs...)))
	}
	if filter.ExcludeID != uuid.Nil {
		query.Where(material.IDNEQ(filter.ExcludeID))
	}
	if filter.Cursor != "" {
		cursor, _ := uuid.Parse(filter.Cursor)
		query.Where(material.IDLT(cursor))
	}
	records, err := query.Order(material.ByID(entsql.OrderDesc())).Limit(filter.Limit + 1).All(ctx)
	if err != nil {
		return ports.SearchResult{}, fmt.Errorf("find materials: %w", err)
	}
	more := len(records) > filter.Limit
	if more {
		records = records[:filter.Limit]
	}
	items, err := repository.projections(ctx, records, false)
	if err != nil {
		return ports.SearchResult{}, err
	}
	result := ports.SearchResult{Records: items}
	if more && len(records) != 0 {
		result.NextCursor = records[len(records)-1].ID.String()
	}
	return result, nil
}

func (repository *ProductionRepository) GetPublic(ctx context.Context, id uuid.UUID, authenticated bool) (domain.PublicMaterial, error) {
	query := repository.client.DB(ctx).Material.Query().Where(
		material.IDEQ(id), material.StatusIDEQ(int(contract.StatusPublished)),
	).WithDifficulty().WithAuthor().WithStats().WithTags(func(tags *generate.TagQuery) {
		tags.WithElements()
	})
	if authenticated {
		query.Where(material.VisibilityIn(material.VisibilityPublic, material.VisibilityAuthenticated))
	} else {
		query.Where(material.VisibilityEQ(material.VisibilityPublic))
	}
	record, err := query.Only(ctx)
	if err != nil {
		return domain.PublicMaterial{}, mapMaterialError(err)
	}
	items, err := repository.projections(ctx, []*generate.Material{record}, true)
	if err != nil {
		return domain.PublicMaterial{}, err
	}
	return items[0], nil
}

func (repository *ProductionRepository) GetAdmin(ctx context.Context, id uuid.UUID) (domain.PublicMaterial, error) {
	record, err := repository.client.DB(ctx).Material.Query().Where(material.IDEQ(id)).
		WithDifficulty().WithAuthor().WithStats().WithTags(func(tags *generate.TagQuery) {
		tags.WithElements()
	}).Only(ctx)
	if err != nil {
		return domain.PublicMaterial{}, mapMaterialError(err)
	}
	items, err := repository.projections(ctx, []*generate.Material{record}, true)
	if err != nil {
		return domain.PublicMaterial{}, err
	}
	return items[0], nil
}

func (repository *ProductionRepository) RelatedPublic(ctx context.Context, id uuid.UUID, authenticated bool, limit int) ([]domain.PublicMaterial, error) {
	current, err := repository.GetPublic(ctx, id, authenticated)
	if err != nil {
		return nil, err
	}
	query := ports.SearchQuery{Authenticated: authenticated, ExcludeID: id, Limit: limit}
	if len(current.Tags) != 0 {
		query.TagIDs = make([]uuid.UUID, len(current.Tags))
		for index, value := range current.Tags {
			query.TagIDs[index] = value.ID
		}
	} else {
		difficultyID := current.DifficultyID
		query.DifficultyID = &difficultyID
	}
	result, err := repository.FindForPublic(ctx, query)
	return result.Records, err
}

func (repository *ProductionRepository) RecordView(
	ctx context.Context,
	materialID uuid.UUID,
	authenticated bool,
) (bool, error) {
	statsID, err := uuid.NewV7()
	if err != nil {
		return false, err
	}
	rows, err := repository.client.DB(ctx).Material.QueryContext(ctx, `
		WITH visible AS (
			SELECT id FROM materials
			WHERE id = $1 AND status_id = $2
			  AND (visibility = 'public' OR ($3 AND visibility = 'authenticated'))
		), advanced AS (
			INSERT INTO material_stats (id, material_id, view_count)
			SELECT $4, id, 1 FROM visible
			ON CONFLICT (material_id) DO UPDATE
			SET view_count = material_stats.view_count + EXCLUDED.view_count
			RETURNING material_id
		)
		SELECT EXISTS (SELECT 1 FROM advanced)`, materialID, int(contract.StatusPublished), authenticated, statsID)
	if err != nil {
		return false, fmt.Errorf("record material view: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var applied bool
	if !rows.Next() {
		return false, sql.ErrNoRows
	}
	if err := rows.Scan(&applied); err != nil {
		return false, err
	}
	return applied, rows.Err()
}

func (repository *ProductionRepository) StoreCommandReceipt(ctx context.Context, receipt domain.MaterialCommandReceipt) error {
	if receipt.EventID == uuid.Nil || receipt.AggregateID == uuid.Nil || receipt.Version < 1 || !json.Valid(receipt.Payload) {
		return domain.ErrMaterialInvalidCommand
	}
	_, err := repository.client.DB(ctx).CommandReceipt.Create().
		SetID(receipt.EventID).
		SetReceiptType("material.command.v1").
		SetScopeType("material").
		SetScopeID(receipt.EventID.String()).
		SetIdempotencyKey(receipt.EventID).
		SetResultPayload(jsontext.Value(receipt.Payload)).
		SetCreatedAt(receipt.OccurredAt.UTC()).
		SetUpdatedAt(receipt.OccurredAt.UTC()).Save(ctx)
	if err != nil {
		return fmt.Errorf("store material command receipt: %w", err)
	}
	return nil
}

func (repository *ProductionRepository) LoadCommandReceipt(ctx context.Context, id uuid.UUID) (domain.MaterialCommandReceipt, bool, error) {
	if id == uuid.Nil {
		return domain.MaterialCommandReceipt{}, false, domain.ErrMaterialInvalidCommand
	}
	record, err := repository.client.DB(ctx).CommandReceipt.Query().Where(
		commandreceipt.ReceiptTypeEQ("material.command.v1"),
		commandreceipt.ScopeTypeEQ("material"),
		commandreceipt.ScopeIDEQ(id.String()),
		commandreceipt.IdempotencyKeyEQ(id),
	).Only(ctx)
	if generate.IsNotFound(err) {
		return domain.MaterialCommandReceipt{}, false, nil
	}
	if err != nil {
		return domain.MaterialCommandReceipt{}, false, fmt.Errorf("load material command receipt: %w", err)
	}
	if record.ResultPayload == nil || !json.Valid(record.ResultPayload) {
		return domain.MaterialCommandReceipt{}, false, domain.ErrMaterialInvalidCommand
	}
	return domain.MaterialCommandReceipt{
		EventID: id, EventType: "material.command.v1", AggregateType: "material",
		Payload: append(json.RawMessage(nil), record.ResultPayload...), OccurredAt: record.CreatedAt,
	}, true, nil
}

func (repository *ProductionRepository) loadCurrent(ctx context.Context, id uuid.UUID) (domain.Material, error) {
	record, err := repository.client.DB(ctx).Material.Query().Where(material.IDEQ(id)).
		WithTags(func(tags *generate.TagQuery) { tags.WithElements() }).Only(ctx)
	if err != nil {
		return domain.Material{}, mapMaterialError(err)
	}
	return materialFromRecord(record), nil
}

func (repository *ProductionRepository) projections(ctx context.Context, records []*generate.Material, includeContent bool) ([]domain.PublicMaterial, error) {
	if len(records) == 0 {
		return []domain.PublicMaterial{}, nil
	}
	artifactIDs := make([]uuid.UUID, len(records))
	for index, record := range records {
		artifactIDs[index] = record.RenderArtifactID
	}
	artifacts, err := repository.client.DB(ctx).ContentRenderArtifact.Query().
		Where(contentrenderartifact.IDIn(artifactIDs...)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("load material render artifacts: %w", err)
	}
	byID := make(map[uuid.UUID]*generate.ContentRenderArtifact, len(artifacts))
	for _, artifact := range artifacts {
		byID[artifact.ID] = artifact
	}
	items := make([]domain.PublicMaterial, len(records))
	for index, record := range records {
		artifact := byID[record.RenderArtifactID]
		if artifact == nil || artifact.SanitizedHTML == nil {
			return nil, domain.ErrMaterialArtifactRejected
		}
		items[index] = publicFromRecord(record, artifact, includeContent)
	}
	return items, nil
}

func (repository *ProductionRepository) createVersion(ctx context.Context, version domain.MaterialVersion) error {
	snapshot, err := json.Marshal(version.Snapshot)
	if err != nil {
		return fmt.Errorf("encode material version snapshot: %w", err)
	}
	_, err = repository.client.DB(ctx).MaterialVersion.Create().
		SetID(version.ID).
		SetMaterialID(version.MaterialID).
		SetVersion(version.Version).
		SetSnapshot(jsontext.Value(snapshot)).
		SetSnapshotChecksum(version.SnapshotChecksum[:]).
		SetCreatedBy(version.CreatedBy).
		SetRenderSourceID(version.RenderSourceID).
		SetRenderSourceKind(materialversion.RenderSourceKind(version.RenderSourceKind)).
		SetSourceChecksum(version.SourceChecksum[:]).
		SetRenderArtifactID(version.RenderArtifactID).
		SetCreatedAt(version.CreatedAt.UTC()).Save(ctx)
	if err != nil {
		return fmt.Errorf("append material version: %w", err)
	}
	return nil
}

func materialFromRecord(record *generate.Material) domain.Material {
	value := domain.Material{
		ID: record.ID, TenantID: record.TenantID, AuthorID: record.AuthorID,
		Title: record.Title, Description: record.Description, Content: record.Content,
		DifficultyID: record.DifficultyID, Status: contract.MaterialStatus(record.StatusID),
		Visibility: domain.MaterialVisibility(record.Visibility), Version: record.Version,
		EstimatedReadTime: record.EstimatedReadMinutes,
		RenderSourceID:    record.RenderSourceID, RenderSourceKind: contentSourceKind(string(record.RenderSourceKind)),
		RenderArtifactID: record.RenderArtifactID, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
	}
	copy(value.SourceChecksum[:], record.SourceChecksum)
	for _, tag := range record.Edges.Tags {
		value.Tags = append(value.Tags, materialTagFromRecord(tag))
	}
	return value
}

func publicFromRecord(record *generate.Material, artifact *generate.ContentRenderArtifact, includeContent bool) domain.PublicMaterial {
	value := domain.PublicMaterial{
		MaterialID: record.ID, Title: record.Title, Description: record.Description,
		AuthorID: record.AuthorID, Status: contract.MaterialStatus(record.StatusID),
		Visibility: domain.MaterialVisibility(record.Visibility), Version: record.Version,
		EstimatedRead: record.EstimatedReadMinutes, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
		RenderArtifactID: record.RenderArtifactID,
	}
	if artifact.SanitizedHTML != nil {
		value.SanitizedHTML = *artifact.SanitizedHTML
	}
	value.RendererVersion = artifact.RendererVersion
	value.SanitizerVersion = artifact.SanitizerPolicyVersion
	if includeContent {
		value.Content = record.Content
	}
	if record.Edges.Difficulty != nil {
		value.DifficultyID = record.Edges.Difficulty.ID
		value.DifficultyName = record.Edges.Difficulty.Name
		value.DifficultyLevel = record.Edges.Difficulty.Level
	}
	if record.Edges.Author != nil {
		value.AuthorName = record.Edges.Author.Username
	}
	if record.Edges.Stats != nil {
		value.ViewCount = record.Edges.Stats.ViewCount
	}
	for _, tag := range record.Edges.Tags {
		value.Tags = append(value.Tags, materialTagFromRecord(tag))
	}
	return value
}

func materialTagFromRecord(record *generate.Tag) domain.MaterialTag {
	value := domain.MaterialTag{ID: record.ID, Name: record.Name}
	for _, element := range record.Edges.Elements {
		value.Elements = append(value.Elements, domain.MaterialTagElement{
			ID: element.ID, Name: element.Name, Code: element.Code,
		})
	}
	return value
}

func versionFromRecord(record *generate.MaterialVersion) (domain.MaterialVersion, error) {
	if record == nil || len(record.SnapshotChecksum) != sha256.Size || len(record.SourceChecksum) != sha256.Size || !json.Valid(record.Snapshot) {
		return domain.MaterialVersion{}, domain.ErrMaterialInvalidCommand
	}
	var snapshot domain.MaterialSnapshot
	if err := json.Unmarshal(record.Snapshot, &snapshot); err != nil {
		return domain.MaterialVersion{}, domain.ErrMaterialInvalidCommand
	}
	canonicalSnapshot, err := json.Marshal(snapshot)
	if err != nil {
		return domain.MaterialVersion{}, domain.ErrMaterialInvalidCommand
	}
	checksum := sha256.Sum256(canonicalSnapshot)
	if !bytes.Equal(checksum[:], record.SnapshotChecksum) {
		return domain.MaterialVersion{}, domain.ErrMaterialInvalidCommand
	}
	value := domain.MaterialVersion{
		ID: record.ID, MaterialID: record.MaterialID, Version: record.Version,
		Snapshot: snapshot, CreatedBy: record.CreatedBy, CreatedAt: record.CreatedAt,
		RenderSourceID: record.RenderSourceID, RenderSourceKind: contentSourceKind(string(record.RenderSourceKind)),
		RenderArtifactID: record.RenderArtifactID,
	}
	copy(value.SnapshotChecksum[:], record.SnapshotChecksum)
	copy(value.SourceChecksum[:], record.SourceChecksum)
	return value, nil
}

func mapMaterialError(err error) error {
	if generate.IsNotFound(err) || errors.Is(err, sql.ErrNoRows) {
		return domain.ErrMaterialNotFound
	}
	return commonent.MapEntError(err, "Material")
}

func contentSourceKind(value string) contentrender.SourceKind {
	return contentrender.SourceKind(value)
}

var _ ports.MaterialEditorRepository = (*ProductionRepository)(nil)
var _ ports.MaterialQueryRepository = (*ProductionRepository)(nil)
var _ ports.MaterialViewRepository = (*ProductionRepository)(nil)
