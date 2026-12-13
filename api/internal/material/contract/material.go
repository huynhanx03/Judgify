package contract

import (
	"time"

	"github.com/google/uuid"
	problemDto "github.com/huynhanx03/judgify/internal/problem/contract"
)

type MaterialStatus int

const (
	StatusPublished MaterialStatus = 1
	StatusArchived  MaterialStatus = 2
)

const (
	MaximumTitleBytes       = 255
	MaximumDescriptionBytes = 1000
	MaximumContentBytes     = 1 << 20
	MaximumTags             = 64
	MaximumSearchBytes      = 256
	MaximumPageSize         = 100
	MaximumChangeBytes      = 500
)

type MaterialResponse struct {
	ID                uuid.UUID
	Title             string
	Description       string
	Content           string
	SanitizedHTML     string
	Difficulty        *problemDto.DifficultyResult
	Tags              []*problemDto.TagResult
	AuthorID          uuid.UUID
	Status            MaterialStatus
	Visibility        string
	ViewCount         int64
	EstimatedReadTime int
	Version           int64
	RenderArtifactID  uuid.UUID
	RendererVersion   string
	SanitizerVersion  string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type CreateMaterialCommand struct {
	CommandID    uuid.UUID
	Title        string
	Description  string
	Content      string
	DifficultyID uuid.UUID
	TagIDs       []uuid.UUID
	Visibility   string
}

// UpdateMaterialCommand contains the complete content snapshot that will be saved.
type UpdateMaterialCommand struct {
	CommandID       uuid.UUID
	Title           string
	Description     string
	Content         string
	DifficultyID    uuid.UUID
	TagIDs          []uuid.UUID
	ExpectedVersion int64
	Visibility      string
}

type MaterialSearchResponse struct {
	Records    []*MaterialResponse
	NextCursor string
}

type AdminMaterialSearchResponse struct {
	Records    []*MaterialResponse
	NextCursor string
}

type MaterialVersionResponse struct {
	ID                uuid.UUID
	MaterialID        uuid.UUID
	Version           int64
	Title             string
	Description       string
	Content           string
	SanitizedHTML     string
	DifficultyID      uuid.UUID
	TagIDs            []uuid.UUID
	Visibility        string
	EstimatedReadTime int
	CreatedBy         uuid.UUID
	CreatedAt         time.Time
	RenderArtifactID  uuid.UUID
	RendererVersion   string
	SanitizerVersion  string
}

type MaterialVersionPage struct {
	Records    []*MaterialVersionResponse
	NextCursor string
}

type MaterialMutationReceipt struct {
	MaterialID       uuid.UUID
	Action           string
	CommandID        uuid.UUID
	EventID          uuid.UUID
	Version          int64
	CommittedAt      time.Time
	IdempotentReplay bool
}
