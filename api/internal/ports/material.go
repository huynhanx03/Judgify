package ports

import (
	"context"

	"github.com/google/uuid"

	contract "github.com/huynhanx03/judgify/internal/material/contract"
	entity "github.com/huynhanx03/judgify/internal/material/domain"
)

type CreateMaterialCommand struct {
	CommandID    uuid.UUID
	AuthorID     uuid.UUID
	Title        string
	Description  string
	Content      []byte
	DifficultyID uuid.UUID
	TagIDs       []uuid.UUID
	Visibility   entity.MaterialVisibility
}

type SaveMaterialCommand struct {
	CommandID       uuid.UUID
	MaterialID      uuid.UUID
	AuthorID        uuid.UUID
	ExpectedVersion int64
	Title           string
	Description     string
	Content         []byte
	DifficultyID    uuid.UUID
	TagIDs          []uuid.UUID
	Visibility      entity.MaterialVisibility
}

type MaterialStatusCommand struct {
	CommandID       uuid.UUID
	MaterialID      uuid.UUID
	ActorID         uuid.UUID
	ExpectedVersion int64
}

type RollbackMaterialCommand struct {
	CommandID       uuid.UUID
	MaterialID      uuid.UUID
	VersionID       uuid.UUID
	ActorID         uuid.UUID
	ExpectedVersion int64
}

type MaterialEditorService interface {
	Create(context.Context, CreateMaterialCommand) (*contract.MaterialMutationReceipt, error)
	Save(context.Context, SaveMaterialCommand) (*contract.MaterialMutationReceipt, error)
	Archive(context.Context, MaterialStatusCommand) (*contract.MaterialMutationReceipt, error)
	Restore(context.Context, MaterialStatusCommand) (*contract.MaterialMutationReceipt, error)
	Rollback(context.Context, RollbackMaterialCommand) (*contract.MaterialMutationReceipt, error)
}

type MaterialEditorRepository interface {
	Lock(context.Context, uuid.UUID) (entity.Material, error)
	Create(context.Context, entity.Material, entity.MaterialVersion, []uuid.UUID) error
	Save(context.Context, int64, entity.Material, entity.MaterialVersion, []uuid.UUID) error
	LoadVersion(context.Context, uuid.UUID, uuid.UUID) (entity.MaterialVersion, error)
	FindVersions(context.Context, uuid.UUID, int64, int) ([]entity.MaterialVersion, error)
	StoreCommandReceipt(context.Context, entity.MaterialCommandReceipt) error
	LoadCommandReceipt(context.Context, uuid.UUID) (entity.MaterialCommandReceipt, bool, error)
}

type SearchQuery struct {
	Text          string
	TagIDs        []uuid.UUID
	DifficultyID  *uuid.UUID
	Status        *entity.MaterialStatus
	ExcludeID     uuid.UUID
	Cursor        string
	Limit         int
	Authenticated bool
}

type SearchResult struct {
	Records    []entity.PublicMaterial
	NextCursor string
}

type MaterialQueryRepository interface {
	FindForPublic(context.Context, SearchQuery) (SearchResult, error)
	FindForAdmin(context.Context, SearchQuery) (SearchResult, error)
	GetPublic(context.Context, uuid.UUID, bool) (entity.PublicMaterial, error)
	GetAdmin(context.Context, uuid.UUID) (entity.PublicMaterial, error)
	RelatedPublic(context.Context, uuid.UUID, bool, int) ([]entity.PublicMaterial, error)
	FindVersions(context.Context, uuid.UUID, int64, int) ([]entity.MaterialVersion, error)
	LoadVersion(context.Context, uuid.UUID, uuid.UUID) (entity.MaterialVersion, error)
}

type MaterialQueryService interface {
	FindForPublic(context.Context, SearchQuery) (*contract.MaterialSearchResponse, error)
	FindForAdmin(context.Context, SearchQuery) (*contract.AdminMaterialSearchResponse, error)
	GetPublic(context.Context, uuid.UUID, bool) (*contract.MaterialResponse, error)
	GetAdmin(context.Context, uuid.UUID) (*contract.MaterialResponse, error)
	Related(context.Context, uuid.UUID, bool, int) ([]*contract.MaterialResponse, error)
	FindVersions(context.Context, uuid.UUID, string, int) (*contract.MaterialVersionPage, error)
	GetVersion(context.Context, uuid.UUID, uuid.UUID) (*contract.MaterialVersionResponse, error)
}

type MaterialViewRepository interface {
	RecordView(context.Context, uuid.UUID, bool) (bool, error)
}

type MaterialViewService interface {
	Record(context.Context, uuid.UUID) (bool, error)
}
