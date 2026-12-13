package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/material/contract"
	"github.com/huynhanx03/judgify/internal/material/domain"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	platformmutation "github.com/huynhanx03/judgify/internal/platform/mutation"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

type EditorDependencies struct {
	Repository ports.MaterialEditorRepository
	Content    contentrender.Repository
	Renderer   *contentrender.Renderer
	Journal    platformmutation.Executor
	Now        func() time.Time
	NewID      func() (uuid.UUID, error)
}

type editorService struct {
	repository ports.MaterialEditorRepository
	content    contentrender.Repository
	renderer   *contentrender.Renderer
	journal    platformmutation.Executor
	now        func() time.Time
	newID      func() (uuid.UUID, error)
}

type savedCommand struct {
	RequestHash string                           `json:"request_hash"`
	Receipt     contract.MaterialMutationReceipt `json:"receipt"`
}

func NewEditorService(dependencies EditorDependencies) (ports.MaterialEditorService, error) {
	if dependencies.Repository == nil || dependencies.Content == nil ||
		dependencies.Renderer == nil || dependencies.Journal == nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	if dependencies.Now == nil {
		dependencies.Now = func() time.Time { return time.Now().UTC() }
	}
	if dependencies.NewID == nil {
		dependencies.NewID = uuid.NewV7
	}
	return &editorService{
		repository: dependencies.Repository,
		content:    dependencies.Content,
		renderer:   dependencies.Renderer,
		journal:    dependencies.Journal,
		now:        dependencies.Now,
		newID:      dependencies.NewID,
	}, nil
}

func (service *editorService) Create(ctx context.Context, command ports.CreateMaterialCommand) (*contract.MaterialMutationReceipt, error) {
	if command.CommandID == uuid.Nil || command.AuthorID == uuid.Nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	tenantID, err := tenantctx.RequireTenant(ctx)
	if err != nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	command.Visibility = defaultVisibility(command.Visibility)
	command.TagIDs = canonicalTagIDs(command.TagIDs)
	if err := validateContent(command.Title, command.Description, command.Content, command.DifficultyID, command.TagIDs, command.Visibility); err != nil {
		return nil, err
	}
	hash, err := requestHash(contract.EventCreatedV1, command)
	if err != nil {
		return nil, err
	}
	if receipt, found, err := service.replay(ctx, command.CommandID, hash); err != nil || found {
		return receipt, err
	}

	materialID, err := service.newID()
	if err != nil {
		return nil, err
	}
	var result *contract.MaterialMutationReceipt
	err = service.journal.Execute(ctx, func(txCtx context.Context) (platformmutation.Command, error) {
		createdAt := service.now().UTC()
		material, version, err := service.buildMaterial(txCtx, materialID, tenantID, command.AuthorID, command.AuthorID, 1, contract.StatusPublished,
			command.Title, command.Description, command.Content, command.DifficultyID, command.TagIDs, command.Visibility, createdAt)
		if err != nil {
			return platformmutation.Command{}, err
		}
		if err := service.repository.Create(txCtx, material, version, version.Snapshot.TagIDs); err != nil {
			return platformmutation.Command{}, err
		}
		result = service.receipt(command.CommandID, contract.EventCreatedV1, material)
		return service.journalCommand(txCtx, command.CommandID, hash, "material created", domain.Material{}, material, result)
	})
	if err != nil {
		if receipt, found, replayErr := service.replay(ctx, command.CommandID, hash); replayErr != nil || found {
			return receipt, replayErr
		}
		return nil, err
	}
	return result, nil
}

func (service *editorService) Save(ctx context.Context, command ports.SaveMaterialCommand) (*contract.MaterialMutationReceipt, error) {
	if command.CommandID == uuid.Nil || command.MaterialID == uuid.Nil || command.AuthorID == uuid.Nil || command.ExpectedVersion < 1 {
		return nil, domain.ErrMaterialInvalidCommand
	}
	command.Visibility = defaultVisibility(command.Visibility)
	command.TagIDs = canonicalTagIDs(command.TagIDs)
	if err := validateContent(command.Title, command.Description, command.Content, command.DifficultyID, command.TagIDs, command.Visibility); err != nil {
		return nil, err
	}
	hash, err := requestHash(contract.EventSavedV1, command)
	if err != nil {
		return nil, err
	}
	if receipt, found, err := service.replay(ctx, command.CommandID, hash); err != nil || found {
		return receipt, err
	}

	var result *contract.MaterialMutationReceipt
	err = service.journal.Execute(ctx, func(txCtx context.Context) (platformmutation.Command, error) {
		current, err := service.repository.Lock(txCtx, command.MaterialID)
		if err != nil {
			return platformmutation.Command{}, err
		}
		if current.Version != command.ExpectedVersion || current.Status == contract.StatusArchived {
			return platformmutation.Command{}, domain.ErrMaterialConflict
		}
		updated, version, err := service.buildMaterial(txCtx, current.ID, current.TenantID, current.AuthorID, command.AuthorID, current.Version+1, current.Status,
			command.Title, command.Description, command.Content, command.DifficultyID, command.TagIDs, command.Visibility, service.now().UTC())
		if err != nil {
			return platformmutation.Command{}, err
		}
		updated.CreatedAt = current.CreatedAt
		if err := service.repository.Save(txCtx, current.Version, updated, version, version.Snapshot.TagIDs); err != nil {
			return platformmutation.Command{}, err
		}
		result = service.receipt(command.CommandID, contract.EventSavedV1, updated)
		return service.journalCommand(txCtx, command.CommandID, hash, "material saved", current, updated, result)
	})
	if err != nil {
		if receipt, found, replayErr := service.replay(ctx, command.CommandID, hash); replayErr != nil || found {
			return receipt, replayErr
		}
		return nil, err
	}
	return result, nil
}

func (service *editorService) Archive(ctx context.Context, command ports.MaterialStatusCommand) (*contract.MaterialMutationReceipt, error) {
	return service.changeStatus(ctx, command, contract.StatusArchived, contract.EventArchivedV1)
}

func (service *editorService) Restore(ctx context.Context, command ports.MaterialStatusCommand) (*contract.MaterialMutationReceipt, error) {
	return service.changeStatus(ctx, command, contract.StatusPublished, contract.EventRestoredV1)
}

func (service *editorService) changeStatus(ctx context.Context, command ports.MaterialStatusCommand, status contract.MaterialStatus, eventType string) (*contract.MaterialMutationReceipt, error) {
	if command.CommandID == uuid.Nil || command.MaterialID == uuid.Nil || command.ActorID == uuid.Nil || command.ExpectedVersion < 1 {
		return nil, domain.ErrMaterialInvalidCommand
	}
	hash, err := requestHash(eventType, command)
	if err != nil {
		return nil, err
	}
	if receipt, found, err := service.replay(ctx, command.CommandID, hash); err != nil || found {
		return receipt, err
	}

	var result *contract.MaterialMutationReceipt
	err = service.journal.Execute(ctx, func(txCtx context.Context) (platformmutation.Command, error) {
		current, err := service.repository.Lock(txCtx, command.MaterialID)
		if err != nil {
			return platformmutation.Command{}, err
		}
		if current.Version != command.ExpectedVersion {
			return platformmutation.Command{}, domain.ErrMaterialConflict
		}
		if current.Status == status {
			return platformmutation.Command{}, domain.ErrMaterialInvalidLifecycle
		}
		updated, version, err := service.buildMaterial(txCtx, current.ID, current.TenantID, current.AuthorID, command.ActorID,
			current.Version+1, status, current.Title, current.Description, []byte(current.Content),
			current.DifficultyID, tagIDs(current.Tags), current.Visibility, service.now().UTC())
		if err != nil {
			return platformmutation.Command{}, err
		}
		updated.CreatedAt = current.CreatedAt
		updated.Tags = materialTags(tagIDs(current.Tags))
		if err := service.repository.Save(txCtx, current.Version, updated, version, tagIDs(current.Tags)); err != nil {
			return platformmutation.Command{}, err
		}
		result = service.receipt(command.CommandID, eventType, updated)
		return service.journalCommand(txCtx, command.CommandID, hash, eventType, current, updated, result)
	})
	if err != nil {
		if receipt, found, replayErr := service.replay(ctx, command.CommandID, hash); replayErr != nil || found {
			return receipt, replayErr
		}
		return nil, err
	}
	return result, nil
}

func (service *editorService) Rollback(ctx context.Context, command ports.RollbackMaterialCommand) (*contract.MaterialMutationReceipt, error) {
	if command.CommandID == uuid.Nil || command.MaterialID == uuid.Nil || command.VersionID == uuid.Nil ||
		command.ActorID == uuid.Nil || command.ExpectedVersion < 1 {
		return nil, domain.ErrMaterialInvalidCommand
	}
	hash, err := requestHash(contract.EventRolledBackV1, command)
	if err != nil {
		return nil, err
	}
	if receipt, found, err := service.replay(ctx, command.CommandID, hash); err != nil || found {
		return receipt, err
	}

	var result *contract.MaterialMutationReceipt
	err = service.journal.Execute(ctx, func(txCtx context.Context) (platformmutation.Command, error) {
		current, err := service.repository.Lock(txCtx, command.MaterialID)
		if err != nil {
			return platformmutation.Command{}, err
		}
		if current.Version != command.ExpectedVersion {
			return platformmutation.Command{}, domain.ErrMaterialConflict
		}
		previous, err := service.repository.LoadVersion(txCtx, command.MaterialID, command.VersionID)
		if err != nil {
			return platformmutation.Command{}, err
		}
		snapshot := previous.Snapshot
		updated, version, err := service.buildMaterial(txCtx, current.ID, current.TenantID, current.AuthorID, command.ActorID,
			current.Version+1, current.Status, snapshot.Title, snapshot.Description, []byte(snapshot.Content),
			snapshot.DifficultyID, snapshot.TagIDs, current.Visibility, service.now().UTC())
		if err != nil {
			return platformmutation.Command{}, err
		}
		updated.CreatedAt = current.CreatedAt
		updated.Tags = materialTags(snapshot.TagIDs)
		if err := service.repository.Save(txCtx, current.Version, updated, version, snapshot.TagIDs); err != nil {
			return platformmutation.Command{}, err
		}
		result = service.receipt(command.CommandID, contract.EventRolledBackV1, updated)
		return service.journalCommand(txCtx, command.CommandID, hash, "material rolled back", current, updated, result)
	})
	if err != nil {
		if receipt, found, replayErr := service.replay(ctx, command.CommandID, hash); replayErr != nil || found {
			return receipt, replayErr
		}
		return nil, err
	}
	return result, nil
}

func (service *editorService) buildMaterial(ctx context.Context, materialID, tenantID, authorID, actorID uuid.UUID, versionNumber int64, status contract.MaterialStatus,
	title, description string, sourceContent []byte, difficultyID uuid.UUID, tags []uuid.UUID, visibility domain.MaterialVisibility, createdAt time.Time,
) (domain.Material, domain.MaterialVersion, error) {
	if materialID == uuid.Nil || tenantID == uuid.Nil || authorID == uuid.Nil || actorID == uuid.Nil || versionNumber < 1 {
		return domain.Material{}, domain.MaterialVersion{}, domain.ErrMaterialInvalidCommand
	}
	normalized, err := contentrender.NormalizeMarkdown(sourceContent)
	if err != nil {
		return domain.Material{}, domain.MaterialVersion{}, err
	}
	versionID, err := service.newID()
	if err != nil {
		return domain.Material{}, domain.MaterialVersion{}, err
	}
	sourceID, err := service.newID()
	if err != nil {
		return domain.Material{}, domain.MaterialVersion{}, err
	}
	source := contentrender.Source{
		ID: sourceID, OwnerContentID: versionID, Kind: contentrender.MaterialBody,
		Checksum: normalized.Checksum, CreatedBy: &actorID, CreatedAt: createdAt,
	}
	source, err = service.content.RegisterSource(ctx, source)
	if err != nil {
		return domain.Material{}, domain.MaterialVersion{}, err
	}
	artifact, err := service.renderer.Render(ctx, contentrender.RenderRequest{
		SourceID: source.ID, SourceKind: source.Kind, SourceChecksum: source.Checksum,
		NormalizedMarkdown: normalized.Bytes,
	})
	if err != nil {
		return domain.Material{}, domain.MaterialVersion{}, err
	}
	if artifact.Status != contentrender.StatusReady {
		return domain.Material{}, domain.MaterialVersion{}, domain.ErrMaterialArtifactRejected
	}
	artifact.CreatedBy = &actorID
	artifact.CreatedAt = createdAt
	artifact, err = service.content.StoreArtifact(ctx, source, artifact)
	if err != nil {
		return domain.Material{}, domain.MaterialVersion{}, err
	}

	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	minutes := estimatedReadMinutes(len(normalized.Bytes))
	material := domain.Material{
		ID: materialID, TenantID: tenantID, AuthorID: authorID,
		Title: title, Description: description, Content: string(normalized.Bytes),
		DifficultyID: difficultyID, Status: status, Visibility: visibility,
		Version: versionNumber, EstimatedReadTime: minutes,
		RenderSourceID: source.ID, RenderSourceKind: source.Kind,
		SourceChecksum: source.Checksum, RenderArtifactID: artifact.ID,
		Tags:      materialTags(tags),
		CreatedAt: createdAt, UpdatedAt: createdAt,
	}
	snapshot := snapshotOf(material, tags)
	checksum, err := checksumSnapshot(snapshot)
	if err != nil {
		return domain.Material{}, domain.MaterialVersion{}, err
	}
	version := domain.MaterialVersion{
		ID: versionID, MaterialID: material.ID, Version: versionNumber,
		Snapshot: snapshot, SnapshotChecksum: checksum, CreatedBy: actorID,
		CreatedAt: createdAt, RenderSourceID: source.ID, RenderSourceKind: source.Kind,
		SourceChecksum: source.Checksum, RenderArtifactID: artifact.ID,
		SanitizedHTML: artifact.SanitizedHTML, RendererVersion: artifact.RendererVersion,
		SanitizerVersion: artifact.SanitizerPolicyVersion,
	}
	return material, version, nil
}

func (service *editorService) journalCommand(ctx context.Context, commandID uuid.UUID, hash, action string,
	before, after domain.Material, receipt *contract.MaterialMutationReceipt,
) (platformmutation.Command, error) {
	requestPayload, err := json.Marshal(savedCommand{RequestHash: hash, Receipt: *receipt})
	if err != nil {
		return platformmutation.Command{}, err
	}
	if err := service.repository.StoreCommandReceipt(ctx, domain.MaterialCommandReceipt{
		EventID: commandID, EventType: receipt.Action, AggregateType: contract.AggregateMaterial,
		AggregateID: receipt.MaterialID, Version: receipt.Version,
		Payload: requestPayload, OccurredAt: receipt.CommittedAt,
	}); err != nil {
		return platformmutation.Command{}, err
	}
	return platformmutation.Command{
		EventID: commandID, OccurredAt: receipt.CommittedAt,
		Action: action, Resource: contract.AggregateMaterial, ResourceID: after.ID.String(),
		Before: materialAuditState(before), After: materialAuditState(after),
		EventType: eventTypeFor(receipt.Action), AggregateType: contract.AggregateMaterial,
		AggregateID: after.ID, AggregateVersion: after.Version,
		Payload: map[string]any{"material_id": after.ID.String(), "version": after.Version, "status": after.Status},
	}, nil
}

func (service *editorService) receipt(commandID uuid.UUID, action string, material domain.Material) *contract.MaterialMutationReceipt {
	return &contract.MaterialMutationReceipt{
		MaterialID: material.ID, Action: action, CommandID: commandID, EventID: commandID,
		Version: material.Version, CommittedAt: service.now().UTC(),
	}
}

func (service *editorService) replay(ctx context.Context, commandID uuid.UUID, hash string) (*contract.MaterialMutationReceipt, bool, error) {
	stored, found, err := service.repository.LoadCommandReceipt(ctx, commandID)
	if err != nil || !found {
		return nil, found, err
	}
	var value savedCommand
	if err := json.Unmarshal(stored.Payload, &value); err != nil || value.RequestHash == "" || value.Receipt.CommandID != commandID {
		return nil, false, domain.ErrMaterialInvalidCommand
	}
	if value.RequestHash != hash {
		return nil, false, domain.ErrMaterialCommandConflict
	}
	value.Receipt.IdempotentReplay = true
	return &value.Receipt, true, nil
}

func requestHash(eventType string, command any) (string, error) {
	encoded, err := json.Marshal(struct {
		Type    string `json:"type"`
		Command any    `json:"command"`
	}{Type: eventType, Command: command})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return fmt.Sprintf("%x", digest[:]), nil
}

func snapshotOf(material domain.Material, tags []uuid.UUID) domain.MaterialSnapshot {
	return domain.MaterialSnapshot{
		Title: material.Title, Description: material.Description, Content: material.Content,
		DifficultyID: material.DifficultyID, TagIDs: canonicalTagIDs(tags),
		Status: material.Status, Visibility: material.Visibility,
		EstimatedReadTime: material.EstimatedReadTime, RenderArtifactID: material.RenderArtifactID,
	}
}

func checksumSnapshot(snapshot domain.MaterialSnapshot) ([32]byte, error) {
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(encoded), nil
}

func validateContent(title, description string, content []byte, difficultyID uuid.UUID, tags []uuid.UUID, visibility domain.MaterialVisibility) error {
	if title == "" || len(title) > contract.MaximumTitleBytes || strings.TrimSpace(title) != title ||
		description == "" || len(description) > contract.MaximumDescriptionBytes || strings.TrimSpace(description) != description ||
		len(content) == 0 || len(content) > contract.MaximumContentBytes || difficultyID == uuid.Nil ||
		len(tags) > contract.MaximumTags || (visibility != domain.MaterialPublic && visibility != domain.MaterialAuthenticated) {
		return domain.ErrMaterialInvalidCommand
	}
	seen := make(map[uuid.UUID]struct{}, len(tags))
	for _, id := range tags {
		if id == uuid.Nil {
			return domain.ErrMaterialInvalidCommand
		}
		if _, exists := seen[id]; exists {
			return domain.ErrMaterialInvalidCommand
		}
		seen[id] = struct{}{}
	}
	return nil
}

func canonicalTagIDs(ids []uuid.UUID) []uuid.UUID {
	values := append([]uuid.UUID(nil), ids...)
	sort.Slice(values, func(i, j int) bool { return values[i].String() < values[j].String() })
	return values
}

func tagIDs(tags []domain.MaterialTag) []uuid.UUID {
	values := make([]uuid.UUID, len(tags))
	for index, tag := range tags {
		values[index] = tag.ID
	}
	return canonicalTagIDs(values)
}

func materialTags(ids []uuid.UUID) []domain.MaterialTag {
	values := make([]domain.MaterialTag, len(ids))
	for index, id := range ids {
		values[index] = domain.MaterialTag{ID: id}
	}
	return values
}

func defaultVisibility(value domain.MaterialVisibility) domain.MaterialVisibility {
	if value == "" {
		return domain.MaterialPublic
	}
	return value
}

func estimatedReadMinutes(contentBytes int) int {
	minutes := contentBytes / 1000
	if minutes < 1 {
		return 1
	}
	return minutes
}

func materialAuditState(material domain.Material) map[string]any {
	if material.ID == uuid.Nil {
		return map[string]any{}
	}
	ids := tagIDs(material.Tags)
	tagValues := make([]string, len(ids))
	for index, id := range ids {
		tagValues[index] = id.String()
	}
	return map[string]any{
		"id": material.ID.String(), "tenant_id": material.TenantID.String(),
		"title": material.Title, "description": material.Description,
		"content_length": len(material.Content), "difficulty_id": material.DifficultyID.String(),
		"tag_ids": tagValues, "status": material.Status, "visibility": material.Visibility,
		"version": material.Version, "render_artifact_id": material.RenderArtifactID.String(),
	}
}

func eventTypeFor(action string) string {
	switch action {
	case contract.EventCreatedV1:
		return contract.EventCreatedV1
	case contract.EventSavedV1:
		return contract.EventSavedV1
	case contract.EventArchivedV1:
		return contract.EventArchivedV1
	case contract.EventRestoredV1:
		return contract.EventRestoredV1
	case contract.EventRolledBackV1:
		return contract.EventRolledBackV1
	default:
		return ""
	}
}

var _ ports.MaterialEditorService = (*editorService)(nil)
