package usecase

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/material/contract"
	"github.com/huynhanx03/judgify/internal/material/domain"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	"github.com/huynhanx03/judgify/internal/ports"
	problemContract "github.com/huynhanx03/judgify/internal/problem/contract"
)

type searchService struct {
	repository ports.MaterialQueryRepository
	content    contentrender.Repository
}

func NewSearchService(repository ports.MaterialQueryRepository, content contentrender.Repository) (ports.MaterialQueryService, error) {
	if repository == nil || content == nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	return &searchService{repository: repository, content: content}, nil
}

func (service *searchService) FindForPublic(ctx context.Context, query ports.SearchQuery) (*contract.MaterialSearchResponse, error) {
	query.Status = nil
	result, err := service.find(ctx, query, false)
	if err != nil {
		return nil, err
	}
	return &contract.MaterialSearchResponse{Records: result.Records, NextCursor: result.NextCursor}, nil
}

func (service *searchService) FindForAdmin(ctx context.Context, query ports.SearchQuery) (*contract.AdminMaterialSearchResponse, error) {
	result, err := service.find(ctx, query, true)
	if err != nil {
		return nil, err
	}
	return &contract.AdminMaterialSearchResponse{Records: result.Records, NextCursor: result.NextCursor}, nil
}

func (service *searchService) find(ctx context.Context, query ports.SearchQuery, admin bool) (searchPage, error) {
	query.Text = strings.TrimSpace(query.Text)
	if err := validateSearch(query); err != nil {
		return searchPage{}, err
	}
	if query.Limit == 0 {
		query.Limit = 24
	}
	var result ports.SearchResult
	var err error
	if admin {
		result, err = service.repository.FindForAdmin(ctx, query)
	} else {
		result, err = service.repository.FindForPublic(ctx, query)
	}
	if err != nil {
		return searchPage{}, err
	}
	page := searchPage{Records: make([]*contract.MaterialResponse, len(result.Records)), NextCursor: result.NextCursor}
	for index, record := range result.Records {
		page.Records[index] = materialResponse(record, false)
	}
	return page, nil
}

func (service *searchService) GetPublic(ctx context.Context, id uuid.UUID, authenticated bool) (*contract.MaterialResponse, error) {
	if id == uuid.Nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	record, err := service.repository.GetPublic(ctx, id, authenticated)
	if err != nil {
		return nil, err
	}
	return materialResponse(record, true), nil
}

func (service *searchService) GetAdmin(ctx context.Context, id uuid.UUID) (*contract.MaterialResponse, error) {
	if id == uuid.Nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	record, err := service.repository.GetAdmin(ctx, id)
	if err != nil {
		return nil, err
	}
	return materialResponse(record, true), nil
}

func (service *searchService) Related(ctx context.Context, id uuid.UUID, authenticated bool, limit int) ([]*contract.MaterialResponse, error) {
	if id == uuid.Nil || limit < 1 || limit > contract.MaximumPageSize {
		return nil, domain.ErrMaterialInvalidCommand
	}
	items, err := service.repository.RelatedPublic(ctx, id, authenticated, limit)
	if err != nil {
		return nil, err
	}
	results := make([]*contract.MaterialResponse, len(items))
	for index, item := range items {
		results[index] = materialResponse(item, false)
	}
	return results, nil
}

func (service *searchService) FindVersions(ctx context.Context, materialID uuid.UUID, cursor string, limit int) (*contract.MaterialVersionPage, error) {
	if materialID == uuid.Nil || limit < 0 || limit > contract.MaximumPageSize || len(cursor) > 20 {
		return nil, domain.ErrMaterialInvalidCommand
	}
	before := int64(0)
	if cursor != "" {
		value, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || value < 2 {
			return nil, domain.ErrMaterialInvalidCommand
		}
		before = value
	}
	if limit == 0 {
		limit = 25
	}
	versions, err := service.repository.FindVersions(ctx, materialID, before, limit+1)
	if err != nil {
		return nil, err
	}
	page := &contract.MaterialVersionPage{Records: make([]*contract.MaterialVersionResponse, min(len(versions), limit))}
	for index := range page.Records {
		page.Records[index] = versionResponse(versions[index], false)
	}
	if len(versions) > limit {
		page.NextCursor = strconv.FormatInt(versions[limit-1].Version, 10)
	}
	return page, nil
}

func (service *searchService) GetVersion(ctx context.Context, materialID, versionID uuid.UUID) (*contract.MaterialVersionResponse, error) {
	if materialID == uuid.Nil || versionID == uuid.Nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	version, err := service.repository.LoadVersion(ctx, materialID, versionID)
	if err != nil {
		return nil, err
	}
	artifact, err := service.content.GetArtifact(ctx, version.RenderArtifactID)
	if err != nil {
		return nil, err
	}
	if artifact.Status != contentrender.StatusReady || artifact.ID != version.RenderArtifactID {
		return nil, domain.ErrMaterialArtifactRejected
	}
	version.SanitizedHTML = artifact.SanitizedHTML
	version.RendererVersion = artifact.RendererVersion
	version.SanitizerVersion = artifact.SanitizerPolicyVersion
	return versionResponse(version, true), nil
}

type searchPage struct {
	Records    []*contract.MaterialResponse
	NextCursor string
}

func validateSearch(query ports.SearchQuery) error {
	if len(query.Text) > contract.MaximumSearchBytes || len(query.TagIDs) > contract.MaximumTags ||
		query.Limit < 0 || query.Limit > contract.MaximumPageSize ||
		(query.DifficultyID != nil && *query.DifficultyID == uuid.Nil) ||
		(query.Status != nil && *query.Status != contract.StatusPublished && *query.Status != contract.StatusArchived) {
		return domain.ErrMaterialInvalidCommand
	}
	if query.Cursor != "" {
		if _, err := uuid.Parse(query.Cursor); err != nil {
			return domain.ErrMaterialInvalidCommand
		}
	}
	seen := make(map[uuid.UUID]struct{}, len(query.TagIDs))
	for _, id := range query.TagIDs {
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

func materialResponse(value domain.PublicMaterial, includeContent bool) *contract.MaterialResponse {
	response := &contract.MaterialResponse{
		ID: value.MaterialID, Title: value.Title, Description: value.Description,
		AuthorID: value.AuthorID, Status: value.Status, Visibility: string(value.Visibility),
		ViewCount: value.ViewCount, EstimatedReadTime: value.EstimatedRead,
		Version: value.Version, RenderArtifactID: value.RenderArtifactID,
		RendererVersion: value.RendererVersion, SanitizerVersion: value.SanitizerVersion,
		CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
		Difficulty: &problemContract.DifficultyResult{
			ID: value.DifficultyID, Name: value.DifficultyName,
			Level: value.DifficultyLevel, Version: 1,
		},
		Tags: make([]*problemContract.TagResult, len(value.Tags)),
	}
	for index, tag := range value.Tags {
		tagResult := &problemContract.TagResult{ID: tag.ID, Name: tag.Name, Version: 1}
		for _, element := range tag.Elements {
			tagResult.Elements = append(tagResult.Elements, &problemContract.TagElementResult{
				ID: element.ID, Name: element.Name, Code: element.Code,
			})
		}
		response.Tags[index] = tagResult
	}
	if includeContent {
		response.Content = value.Content
		response.SanitizedHTML = value.SanitizedHTML
	}
	return response
}

func versionResponse(value domain.MaterialVersion, includeContent bool) *contract.MaterialVersionResponse {
	response := &contract.MaterialVersionResponse{
		ID: value.ID, MaterialID: value.MaterialID, Version: value.Version,
		Title: value.Snapshot.Title, Description: value.Snapshot.Description,
		DifficultyID:      value.Snapshot.DifficultyID,
		TagIDs:            append([]uuid.UUID(nil), value.Snapshot.TagIDs...),
		Visibility:        string(value.Snapshot.Visibility),
		EstimatedReadTime: value.Snapshot.EstimatedReadTime,
		CreatedBy:         value.CreatedBy, CreatedAt: value.CreatedAt,
		RenderArtifactID: value.RenderArtifactID,
		RendererVersion:  value.RendererVersion, SanitizerVersion: value.SanitizerVersion,
	}
	if includeContent {
		response.Content = value.Snapshot.Content
		response.SanitizedHTML = value.SanitizedHTML
	}
	return response
}

var _ ports.MaterialQueryService = (*searchService)(nil)
