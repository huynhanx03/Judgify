package usecase

import (
	"context"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/authctx"
	entity "github.com/huynhanx03/judgify/internal/material/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

type viewService struct {
	repository ports.MaterialViewRepository
}

type ViewDependencies struct {
	Repository ports.MaterialViewRepository
}

func NewViewService(dependencies ViewDependencies) (ports.MaterialViewService, error) {
	if dependencies.Repository == nil {
		return nil, entity.ErrMaterialInvalidCommand
	}
	return &viewService{
		repository: dependencies.Repository,
	}, nil
}

func (service *viewService) Record(ctx context.Context, materialID uuid.UUID) (bool, error) {
	if materialID == uuid.Nil {
		return false, entity.ErrMaterialInvalidCommand
	}
	userID, authenticated := authctx.UserID(ctx)
	authenticated = authenticated && userID != uuid.Nil
	return service.repository.RecordView(ctx, materialID, authenticated)
}

var _ ports.MaterialViewService = (*viewService)(nil)
