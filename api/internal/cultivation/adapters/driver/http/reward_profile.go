package http

import (
	"context"
	"encoding/hex"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"

	"github.com/huynhanx03/judgify/internal/authctx"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	"github.com/huynhanx03/judgify/internal/localization"
	"github.com/huynhanx03/judgify/internal/ports"
)

type RewardProfileHandler interface {
	CurrentSelf(context.Context) (*rewardProfileResponse, error)
}

type rewardProfileHandler struct {
	service    ports.RewardProfileService
	translator localization.SeedTranslator
}

func NewRewardProfileHandler(
	service ports.RewardProfileService,
	translators ...localization.SeedTranslator,
) RewardProfileHandler {
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &rewardProfileHandler{service: service, translator: translator}
}

func (handler *rewardProfileHandler) CurrentSelf(
	ctx context.Context,
) (*rewardProfileResponse, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok || userID == uuid.Nil {
		return nil, apperr.New(apperr.CodeUnauthorized, "unauthorized", nil)
	}
	profile, err := handler.service.Current(ctx, userID)
	if err != nil {
		return nil, err
	}
	response := &rewardProfileResponse{
		Traits: toRewardProfileTraitResponses(profile.Traits),
	}
	handler.localize(ctx, response.Traits)
	return response, nil
}

func (handler *rewardProfileHandler) localize(ctx context.Context, traits []rewardProfileTraitResponse) {
	for index := range traits {
		trait := &traits[index]
		trait.TraitName = localization.LocalizeSeed(ctx, handler.translator, "trait", trait.TraitName)
		trait.Description = localization.LocalizeSeed(ctx, handler.translator, "trait", trait.Description)
		trait.RarityName = localization.LocalizeSeed(ctx, handler.translator, "rarity", trait.RarityName)
	}
}

func toRewardProfileTraitResponses(
	traits []entity.RewardProfileTrait,
) []rewardProfileTraitResponse {
	responses := make([]rewardProfileTraitResponse, len(traits))
	for index, assignment := range traits {
		responses[index] = rewardProfileTraitResponse{
			TraitID:     assignment.TraitID.String(),
			TraitCode:   assignment.TraitCode,
			TraitType:   assignment.TraitType,
			TraitName:   assignment.TraitName,
			Description: assignment.Description,
			RarityCode:  assignment.RarityCode,
			RarityName:  assignment.RarityName,
			Slot:        assignment.Slot,
			SlotOrder:   assignment.SlotOrder,
			EffectRevision: traitEffectRevisionResponse{
				ID:          assignment.EffectRevision.ID.String(),
				Revision:    assignment.EffectRevision.Revision,
				Effect:      assignment.EffectRevision.Effect,
				Checksum:    hex.EncodeToString(assignment.EffectRevision.Checksum[:]),
				EffectiveAt: assignment.EffectRevision.EffectiveAt,
			},
		}
	}
	return responses
}
