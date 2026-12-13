package http

import (
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/material/contract"
	"github.com/huynhanx03/judgify/internal/ports"
)

type materialSearchRequest struct {
	Text         string   `json:"text" validate:"omitempty,max=256"`
	TagIDs       []string `json:"tag_ids" validate:"max=64,dive,uuid"`
	DifficultyID *string  `json:"difficulty_id" validate:"omitempty,uuid"`
	Cursor       string   `json:"cursor" validate:"omitempty,max=36,uuid"`
	Limit        int      `json:"limit" validate:"omitempty,min=1,max=100"`
}

type adminMaterialSearchRequest struct {
	Text         string   `json:"text" validate:"omitempty,max=256"`
	TagIDs       []string `json:"tag_ids" validate:"max=64,dive,uuid"`
	DifficultyID *string  `json:"difficulty_id" validate:"omitempty,uuid"`
	Status       *int     `json:"status" validate:"omitempty,oneof=0 1"`
	Cursor       string   `json:"cursor" validate:"omitempty,max=36,uuid"`
	Limit        int      `json:"limit" validate:"omitempty,min=1,max=100"`
}

type materialIDRequest struct {
	ID string `uri:"id" validate:"required,uuid"`
}

type relatedMaterialRequest struct {
	ID    string `uri:"id" validate:"required,uuid"`
	Limit int    `form:"limit" validate:"omitempty,min=1,max=100"`
}

type createMaterialRequest struct {
	Title        string   `json:"title" validate:"required,min=1,max=255"`
	Description  string   `json:"description" validate:"required,min=1,max=1000"`
	Content      string   `json:"content" validate:"required,max=1048576"`
	DifficultyID string   `json:"difficulty_id" validate:"required,uuid"`
	TagIDs       []string `json:"tag_ids" validate:"max=64,dive,uuid"`
	Visibility   string   `json:"visibility" validate:"omitempty,oneof=public authenticated"`
}

type saveMaterialRequest struct {
	ID              string   `uri:"id" validate:"required,uuid"`
	Title           string   `json:"title" validate:"required,min=1,max=255"`
	Description     string   `json:"description" validate:"required,min=1,max=1000"`
	Content         string   `json:"content" validate:"required,max=1048576"`
	DifficultyID    string   `json:"difficulty_id" validate:"required,uuid"`
	TagIDs          []string `json:"tag_ids" validate:"max=64,dive,uuid"`
	Visibility      string   `json:"visibility" validate:"omitempty,oneof=public authenticated"`
	ExpectedVersion int64    `json:"expected_version" validate:"required,min=1"`
}

type materialStatusRequest struct {
	ID              string `uri:"id" validate:"required,uuid"`
	ExpectedVersion int64  `json:"expected_version" validate:"required,min=1"`
}

type rollbackMaterialRequest struct {
	ID              string `uri:"id" validate:"required,uuid"`
	VersionID       string `json:"version_id" validate:"required,uuid"`
	ExpectedVersion int64  `json:"expected_version" validate:"required,min=1"`
}

type materialVersionListRequest struct {
	ID     string `uri:"id" validate:"required,uuid"`
	Cursor string `form:"cursor" validate:"omitempty,max=20,numeric"`
	Limit  int    `form:"limit" validate:"omitempty,min=1,max=100"`
}

type materialVersionRequest struct {
	ID        string `uri:"id" validate:"required,uuid"`
	VersionID string `uri:"version_id" validate:"required,uuid"`
}

type MaterialResponse struct {
	ID                string                 `json:"id"`
	Title             string                 `json:"title"`
	Description       string                 `json:"description"`
	Content           string                 `json:"content,omitempty"`
	SanitizedHTML     string                 `json:"sanitized_html,omitempty"`
	Difficulty        *materialDifficultyDTO `json:"difficulty"`
	Tags              []*materialTagDTO      `json:"tags"`
	AuthorID          string                 `json:"author_id"`
	Status            int                    `json:"status"`
	Visibility        string                 `json:"visibility"`
	ViewCount         int64                  `json:"view_count"`
	EstimatedReadTime int                    `json:"estimated_read_minutes"`
	Version           int64                  `json:"version"`
	RenderArtifactID  string                 `json:"render_artifact_id"`
	RendererVersion   string                 `json:"renderer_version"`
	SanitizerVersion  string                 `json:"sanitizer_policy_version"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

type materialDifficultyDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Level       int    `json:"level"`
	ExpReward   int64  `json:"exp_reward"`
	Description string `json:"description"`
	Version     int64  `json:"version"`
}

type materialTagDTO struct {
	ID       string                   `json:"id"`
	Name     string                   `json:"name"`
	Elements []*materialTagElementDTO `json:"elements"`
}

type materialTagElementDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

type materialSearchResponse struct {
	Records    []*MaterialResponse `json:"records"`
	NextCursor string              `json:"next_cursor,omitempty"`
}

type materialMutationReceipt struct {
	MaterialID       string `json:"material_id"`
	Action           string `json:"action"`
	CommandID        string `json:"command_id"`
	EventID          string `json:"event_id"`
	Version          int64  `json:"version"`
	CommittedAt      string `json:"committed_at"`
	IdempotentReplay bool   `json:"idempotent_replay"`
}

type materialVersionResponse struct {
	ID                string   `json:"id"`
	MaterialID        string   `json:"material_id"`
	Version           int64    `json:"version"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
	Content           string   `json:"content,omitempty"`
	SanitizedHTML     string   `json:"sanitized_html,omitempty"`
	DifficultyID      string   `json:"difficulty_id"`
	TagIDs            []string `json:"tag_ids"`
	Visibility        string   `json:"visibility"`
	EstimatedReadTime int      `json:"estimated_read_minutes"`
	CreatedBy         string   `json:"created_by"`
	CreatedAt         string   `json:"created_at"`
	RenderArtifactID  string   `json:"render_artifact_id"`
	RendererVersion   string   `json:"renderer_version"`
	SanitizerVersion  string   `json:"sanitizer_policy_version"`
}

type materialVersionPage struct {
	Records    []*materialVersionResponse `json:"records"`
	NextCursor string                     `json:"next_cursor,omitempty"`
}

type recordMaterialViewResponse struct {
	Counted bool `json:"counted"`
}

func searchQuery(request *materialSearchRequest) (ports.SearchQuery, error) {
	tagIDs, err := parseIDs(request.TagIDs)
	if err != nil {
		return ports.SearchQuery{}, err
	}
	query := ports.SearchQuery{Text: request.Text, TagIDs: tagIDs, Cursor: request.Cursor, Limit: request.Limit}
	if request.DifficultyID != nil {
		id, err := parseID(*request.DifficultyID)
		if err != nil {
			return ports.SearchQuery{}, err
		}
		query.DifficultyID = &id
	}
	return query, nil
}

func parseID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errInvalidMaterialRequest
	}
	return id, nil
}

func parseIDs(values []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, len(values))
	for index, value := range values {
		id, err := parseID(value)
		if err != nil {
			return nil, err
		}
		ids[index] = id
	}
	return ids, nil
}

func responsePage(records []*contract.MaterialResponse, cursor string) *materialSearchResponse {
	result := &materialSearchResponse{Records: make([]*MaterialResponse, len(records)), NextCursor: cursor}
	for index, value := range records {
		result.Records[index] = mapMaterial(value)
	}
	return result
}

func mapMaterial(value *contract.MaterialResponse) *MaterialResponse {
	if value == nil {
		return nil
	}
	result := &MaterialResponse{
		ID: value.ID.String(), Title: value.Title, Description: value.Description,
		Content: value.Content, SanitizedHTML: value.SanitizedHTML,
		AuthorID: value.AuthorID.String(), Status: int(value.Status), Visibility: value.Visibility,
		ViewCount: value.ViewCount, EstimatedReadTime: value.EstimatedReadTime,
		Version: value.Version, RenderArtifactID: value.RenderArtifactID.String(),
		RendererVersion: value.RendererVersion, SanitizerVersion: value.SanitizerVersion,
		CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
		Tags: make([]*materialTagDTO, len(value.Tags)),
	}
	if value.Difficulty != nil {
		result.Difficulty = &materialDifficultyDTO{
			ID: value.Difficulty.ID.String(), Name: value.Difficulty.Name,
			Level: value.Difficulty.Level, ExpReward: value.Difficulty.ExpReward,
			Description: value.Difficulty.Description, Version: value.Difficulty.Version,
		}
	}
	for index, tag := range value.Tags {
		if tag == nil {
			continue
		}
		item := &materialTagDTO{ID: tag.ID.String(), Name: tag.Name, Elements: make([]*materialTagElementDTO, len(tag.Elements))}
		for elementIndex, element := range tag.Elements {
			if element != nil {
				item.Elements[elementIndex] = &materialTagElementDTO{
					ID: element.ID.String(), Name: element.Name, Code: element.Code,
				}
			}
		}
		result.Tags[index] = item
	}
	return result
}

func mapReceipt(value *contract.MaterialMutationReceipt) *materialMutationReceipt {
	if value == nil {
		return nil
	}
	return &materialMutationReceipt{
		MaterialID: value.MaterialID.String(), Action: value.Action,
		CommandID: value.CommandID.String(), EventID: value.EventID.String(),
		Version: value.Version, CommittedAt: value.CommittedAt.UTC().Format(time.RFC3339Nano),
		IdempotentReplay: value.IdempotentReplay,
	}
}

func mapMaterialVersion(value *contract.MaterialVersionResponse) *materialVersionResponse {
	if value == nil {
		return nil
	}
	tags := make([]string, len(value.TagIDs))
	for index, id := range value.TagIDs {
		tags[index] = id.String()
	}
	return &materialVersionResponse{
		ID: value.ID.String(), MaterialID: value.MaterialID.String(), Version: value.Version,
		Title: value.Title, Description: value.Description, Content: value.Content,
		SanitizedHTML: value.SanitizedHTML, DifficultyID: value.DifficultyID.String(),
		TagIDs: tags, Visibility: value.Visibility,
		EstimatedReadTime: value.EstimatedReadTime, CreatedBy: value.CreatedBy.String(),
		CreatedAt:        value.CreatedAt.UTC().Format(time.RFC3339Nano),
		RenderArtifactID: value.RenderArtifactID.String(), RendererVersion: value.RendererVersion,
		SanitizerVersion: value.SanitizerVersion,
	}
}
