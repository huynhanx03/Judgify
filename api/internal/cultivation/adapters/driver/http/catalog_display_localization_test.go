package http

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/security/authentication"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/stretchr/testify/require"
)

type rewardProfileServiceStub struct {
	ports.RewardProfileService
	profile entity.UserRewardProfile
}

func (stub rewardProfileServiceStub) Current(context.Context, uuid.UUID) (entity.UserRewardProfile, error) {
	return stub.profile, nil
}

func TestRewardProfileResponseLocalizesTraitAndRaritySnapshots(t *testing.T) {
	userID := uuid.New()
	profile := entity.UserRewardProfile{
		UserID: userID,
		Traits: []entity.RewardProfileTrait{{
			TraitID: uuid.New(), TraitName: "trait.local_root_bone.name",
			Description: "trait.local_root_bone.description", RarityName: "rarity.common.name",
			EffectRevision: entity.TraitEffectRevision{ID: uuid.New()},
		}},
	}
	calls := make([]translationCall, 0, 3)
	translator := translationStub{calls: &calls, texts: map[string]string{
		"trait.local_root_bone.name":        "Tạp Linh Căn",
		"trait.local_root_bone.description": "Căn cốt mặc định.",
		"rarity.common.name":                "Phàm Phẩm",
	}}

	principal := authentication.Principal{
		Authenticated:      true,
		Subject:            userID.String(),
		UserID:             userID.String(),
		SessionID:          uuid.NewString(),
		TokenID:            uuid.NewString(),
		AuthenticatedAt:    time.Now().Add(-time.Minute),
		SecurityVersion:    1,
		AuthenticatedUntil: time.Now().Add(time.Hour),
	}
	ctx := authentication.WithPrincipal(context.Background(), principal)
	response, err := NewRewardProfileHandler(rewardProfileServiceStub{profile: profile}, translator).CurrentSelf(ctx)

	require.NoError(t, err)
	require.Len(t, response.Traits, 1)
	require.Equal(t, "Tạp Linh Căn", response.Traits[0].TraitName)
	require.Equal(t, "Căn cốt mặc định.", response.Traits[0].Description)
	require.Equal(t, "Phàm Phẩm", response.Traits[0].RarityName)
	require.Equal(t, []translationCall{
		{entity: "trait", key: "trait.local_root_bone.name", locale: "vi"},
		{entity: "trait", key: "trait.local_root_bone.description", locale: "vi"},
		{entity: "rarity", key: "rarity.common.name", locale: "vi"},
	}, calls)
}
