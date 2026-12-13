package usecase

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"

	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

type rewardProfileService struct {
	repository ports.RewardProfileRepository
}

func NewRewardProfileService(repository ports.RewardProfileRepository) (ports.RewardProfileService, error) {
	if repository == nil {
		return nil, entity.ErrInvalidRewardProfile
	}
	return &rewardProfileService{repository: repository}, nil
}

func (service *rewardProfileService) Current(
	ctx context.Context,
	userID uuid.UUID,
) (entity.UserRewardProfile, error) {
	if service == nil || ctx == nil || userID == uuid.Nil {
		return entity.UserRewardProfile{}, invalidRewardProfileRequest(entity.ErrInvalidRewardProfile)
	}
	profile, err := service.repository.Current(ctx, userID)
	return profile, mapRewardProfileError(err)
}

func mapRewardProfileError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, entity.ErrRewardProfileNotFound):
		return apperr.New(apperr.CodeNotFound, "reward profile not found", err)
	case errors.Is(err, entity.ErrRewardProfileConflict):
		return apperr.New(apperr.CodeConflict, "reward profile already assigned", err)
	case errors.Is(err, entity.ErrInvalidRewardProfile),
		errors.Is(err, entity.ErrInvalidTraitEffect):
		return invalidRewardProfileRequest(err)
	default:
		return err
	}
}

func invalidRewardProfileRequest(err error) error {
	return apperr.New(apperr.CodeBadRequest, "invalid reward profile request", err)
}
