package domain

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

func TestBuildRewardSnapshotRejectsInvalidCatalogFacts(t *testing.T) {
	t.Parallel()

	mutations := map[string]func(*RewardFacts){
		"missing difficulty": func(facts *RewardFacts) {
			facts.Difficulty.ID = uuid.Nil
		},
		"invalid difficulty version": func(facts *RewardFacts) {
			facts.Difficulty.Version = problemcontract.MaximumDifficultyVersion + 1
		},
		"negative reward": func(facts *RewardFacts) {
			facts.Difficulty.BaseExperience = -1
		},
		"duplicate tag": func(facts *RewardFacts) {
			facts.Tags = append(facts.Tags, facts.Tags[0])
		},
		"too many elements": func(facts *RewardFacts) {
			facts.Elements = make([]TaxonomyFact, problemcontract.MaximumElements+1)
		},
	}
	for name, mutate := range mutations {
		name, mutate := name, mutate
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			facts := validRewardFacts()
			mutate(&facts)

			snapshot, err := BuildRewardSnapshot(facts)
			require.Error(t, err)
			require.Equal(t, RewardSnapshot{}, snapshot)
		})
	}
}

func TestBuildRewardSnapshotIsCanonicalAndAllocatesAllElementWeight(t *testing.T) {
	t.Parallel()

	facts := validRewardFacts()
	reversed := validRewardFacts()
	slices.Reverse(reversed.Tags)
	slices.Reverse(reversed.Elements)

	snapshot, err := BuildRewardSnapshot(facts)
	require.NoError(t, err)
	reversedSnapshot, err := BuildRewardSnapshot(reversed)
	require.NoError(t, err)
	require.Equal(t, snapshot, reversedSnapshot)
	require.NoError(t, snapshot.Validate())
	require.NotEqual(t, [32]byte{}, snapshot.Checksum)
	require.Len(t, snapshot.Tags.Items, 2)
	require.Len(t, snapshot.Elements.Items, 3)

	weight := 0
	for _, element := range snapshot.Elements.Items {
		weight += element.WeightBasisPoints
	}
	require.Equal(t, problemcontract.MaximumRewardWeightBasisPoints, weight)
}

func TestBuildRewardSnapshotKeepsDifficultyRewardAndAllowsNoElements(t *testing.T) {
	t.Parallel()

	facts := validRewardFacts()
	facts.Elements = nil

	snapshot, err := BuildRewardSnapshot(facts)
	require.NoError(t, err)
	require.Equal(t, facts.Difficulty.ID, snapshot.DifficultyID)
	require.Equal(t, facts.Difficulty.Version, snapshot.DifficultyVersion)
	require.Equal(t, facts.Difficulty.BaseExperience, snapshot.BaseExperience)
	require.Nil(t, snapshot.Elements)
	require.NoError(t, snapshot.Validate())
}

func validRewardFacts() RewardFacts {
	return RewardFacts{
		Difficulty: DifficultyRewardFact{
			ID:      uuid.MustParse("00000000-0000-4000-8000-000000000001"),
			Version: 2, Name: "Medium", Level: 2, Description: "Intermediate", BaseExperience: 750,
		},
		Tags: []TaxonomyFact{
			{ID: uuid.MustParse("00000000-0000-4000-8000-000000000020"), Version: 1, Name: "Arrays"},
			{ID: uuid.MustParse("00000000-0000-4000-8000-000000000010"), Version: 3, Name: "Sorting"},
		},
		Elements: []TaxonomyFact{
			{ID: uuid.MustParse("00000000-0000-4000-8000-000000000040"), Version: 1, Name: "Water", Code: "water"},
			{ID: uuid.MustParse("00000000-0000-4000-8000-000000000030"), Version: 2, Name: "Fire", Code: "fire"},
			{ID: uuid.MustParse("00000000-0000-4000-8000-000000000050"), Version: 1, Name: "Earth", Code: "earth"},
		},
	}
}
