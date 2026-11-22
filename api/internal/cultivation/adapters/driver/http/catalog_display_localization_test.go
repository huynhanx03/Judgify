package http

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/cultivation/contract"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	"github.com/huynhanx03/judgify/internal/testutil/mocks"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestRankingResponseLocalizesRankAndLevelNames(t *testing.T) {
	controller := gomock.NewController(t)
	service := mocks.NewMockRankingService(controller)
	service.EXPECT().Find(context.Background(), entity.RankingByRating, "", 0).Return(&contract.RankingPageResponse{
		Entries: []*contract.RankingEntry{{
			RankTitle: "rank.qi_refining.name",
			LevelName: "level.mortal.name",
		}},
	}, nil)
	calls := make([]translationCall, 0, 2)
	translator := translationStub{calls: &calls, texts: map[string]string{
		"rank.qi_refining.name": "Luyện Khí Kỳ",
		"level.mortal.name":     "Phàm Nhân",
	}}

	response, err := NewRankingHandler(service, translator).GetByRating(context.Background(), &rankingPageRequest{})

	require.NoError(t, err)
	require.Equal(t, "Luyện Khí Kỳ", response.Entries[0].RankTitle)
	require.Equal(t, "Phàm Nhân", response.Entries[0].LevelName)
	require.Equal(t, []translationCall{
		{entity: "rank", key: "rank.qi_refining.name", locale: "vi"},
		{entity: "level", key: "level.mortal.name", locale: "vi"},
	}, calls)
}

func TestRewardProfileResponseLocalizesTraitAndRaritySnapshots(t *testing.T) {
	controller := gomock.NewController(t)
	service := mocks.NewMockRewardProfileService(controller)
	userID := uuid.New()
	profile := entity.UserRewardProfileRevision{
		ID: uuid.New(), UserID: userID,
		Traits: []entity.RewardProfileTrait{{
			TraitID: uuid.New(), TraitName: "trait.local_root_bone.name",
			Description: "trait.local_root_bone.description", RarityName: "rarity.common.name",
			EffectRevision: entity.TraitEffectRevision{ID: uuid.New()},
		}},
	}
	service.EXPECT().Current(context.Background(), userID).Return(profile, nil)
	calls := make([]translationCall, 0, 3)
	translator := translationStub{calls: &calls, texts: map[string]string{
		"trait.local_root_bone.name":        "Tạp Linh Căn",
		"trait.local_root_bone.description": "Căn cốt mặc định.",
		"rarity.common.name":                "Phàm Phẩm",
	}}

	response, err := NewRewardProfileHandler(service, translator).Current(
		context.Background(), &rewardProfileUserRequest{UserID: userID.String()},
	)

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
