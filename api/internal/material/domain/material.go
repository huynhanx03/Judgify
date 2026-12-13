package domain

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	materialcontract "github.com/huynhanx03/judgify/internal/material/contract"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
)

type MaterialStatus = materialcontract.MaterialStatus

const (
	MaterialPublished = materialcontract.StatusPublished
	MaterialArchived  = materialcontract.StatusArchived
)

type MaterialVisibility string

const (
	MaterialPublic        MaterialVisibility = "public"
	MaterialAuthenticated MaterialVisibility = "authenticated"
)

var (
	ErrMaterialNotFound         = errors.New("material not found")
	ErrMaterialConflict         = errors.New("material version conflict")
	ErrMaterialCommandConflict  = errors.New("material command identity conflicts with committed request")
	ErrMaterialInvalidCommand   = errors.New("invalid material command")
	ErrMaterialInvalidLifecycle = errors.New("invalid material status transition")
	ErrMaterialArtifactRejected = errors.New("material render artifact rejected")
)

// Material is the current tenant-owned content projection.
type Material struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	AuthorID          uuid.UUID
	Title             string
	Description       string
	Content           string
	DifficultyID      uuid.UUID
	Status            MaterialStatus
	Visibility        MaterialVisibility
	Version           int64
	EstimatedReadTime int
	RenderSourceID    uuid.UUID
	RenderSourceKind  contentrender.SourceKind
	SourceChecksum    [32]byte
	RenderArtifactID  uuid.UUID
	Tags              []MaterialTag
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type MaterialTag struct {
	ID       uuid.UUID            `json:"id"`
	Name     string               `json:"name"`
	Elements []MaterialTagElement `json:"elements"`
}

type MaterialTagElement struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Code string    `json:"code"`
}

type MaterialSnapshot struct {
	Title             string             `json:"title"`
	Description       string             `json:"description"`
	Content           string             `json:"content"`
	DifficultyID      uuid.UUID          `json:"difficulty_id"`
	TagIDs            []uuid.UUID        `json:"tag_ids"`
	Status            MaterialStatus     `json:"status"`
	Visibility        MaterialVisibility `json:"visibility"`
	EstimatedReadTime int                `json:"estimated_read_minutes"`
	RenderArtifactID  uuid.UUID          `json:"render_artifact_id"`
}

type MaterialVersion struct {
	ID               uuid.UUID
	MaterialID       uuid.UUID
	Version          int64
	Snapshot         MaterialSnapshot
	SnapshotChecksum [32]byte
	CreatedBy        uuid.UUID
	CreatedAt        time.Time
	RenderSourceID   uuid.UUID
	RenderSourceKind contentrender.SourceKind
	SourceChecksum   [32]byte
	RenderArtifactID uuid.UUID
	SanitizedHTML    string
	RendererVersion  string
	SanitizerVersion string
}

type PublicMaterial struct {
	MaterialID       uuid.UUID
	Title            string
	Description      string
	SanitizedHTML    string
	DifficultyID     uuid.UUID
	DifficultyName   string
	DifficultyLevel  int
	Tags             []MaterialTag
	AuthorID         uuid.UUID
	AuthorName       string
	EstimatedRead    int
	CreatedAt        time.Time
	UpdatedAt        time.Time
	ViewCount        int64
	Version          int64
	RenderArtifactID uuid.UUID
	RendererVersion  string
	SanitizerVersion string
	Visibility       MaterialVisibility
	Status           MaterialStatus
	Content          string
}

type MaterialCommandReceipt struct {
	EventID       uuid.UUID
	EventType     string
	AggregateType string
	AggregateID   uuid.UUID
	Version       int64
	Payload       json.RawMessage
	OccurredAt    time.Time
}
