package db

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	intake "github.com/huynhanx03/judgify/internal/application/workflow/submissionintake"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
)

func TestValidRewardSnapshotVerifiesCanonicalFactsAndChecksum(t *testing.T) {
	t.Parallel()

	reward, encoded := submissionRewardFixture(t)
	require.True(t, validRewardSnapshot(encoded, reward.Checksum))

	tampered := append(json.RawMessage(nil), encoded...)
	var document map[string]any
	require.NoError(t, json.Unmarshal(tampered, &document))
	document["base_exp"] = float64(reward.BaseExperience + 1)
	tampered, err := json.Marshal(document)
	require.NoError(t, err)
	require.False(t, validRewardSnapshot(tampered, reward.Checksum))

	document["unexpected"] = true
	unknownField, err := json.Marshal(document)
	require.NoError(t, err)
	require.False(t, validRewardSnapshot(unknownField, reward.Checksum))
}

func TestValidSubmissionProblemSnapshotEnforcesExactRewardFence(t *testing.T) {
	t.Parallel()

	reward, encoded := submissionRewardFixture(t)
	problemID := uuid.MustParse("00000000-0000-0000-0000-000000000101")
	problemVersionID := uuid.MustParse("00000000-0000-0000-0000-000000000102")
	testsetRevisionID := uuid.MustParse("00000000-0000-0000-0000-000000000103")
	request := intake.ProblemRequest{
		ProblemID:                  problemID,
		ExpectedProblemVersionID:   &problemVersionID,
		ExpectedTestsetRevisionID:  &testsetRevisionID,
		ExpectedCheckerKey:         "token",
		ExpectedCheckerVersion:     "1",
		ExpectedCheckerConfig:      json.RawMessage(`{}`),
		ExpectedAllowedRuntimeKeys: []string{"go"},
		ExpectedSnapshotChecksum:   &reward.Checksum,
		RuntimeKey:                 "go",
	}
	result := intake.ProblemSnapshot{
		ProblemID:              problemID,
		ProblemVersionID:       problemVersionID,
		TestsetRevisionID:      testsetRevisionID,
		TestPackageSHA256:      [32]byte{1},
		CheckerKey:             "token",
		CheckerVersion:         "1",
		CheckerConfig:          json.RawMessage(`{}`),
		AllowedRuntimeKeys:     []string{"go"},
		RewardSnapshot:         encoded,
		RewardSnapshotChecksum: reward.Checksum,
		CPUTimeMilliseconds:    1,
		WallTimeMilliseconds:   1,
		MemoryKilobytes:        1,
		OutputBytes:            1,
		ProcessCount:           1,
		TestCount:              1,
	}
	require.True(t, validSubmissionProblemSnapshot(request, result))

	request.ExpectedSnapshotChecksum = &[32]byte{1}
	require.False(t, validSubmissionProblemSnapshot(request, result))
}

func submissionRewardFixture(t *testing.T) (problementity.RewardSnapshot, json.RawMessage) {
	t.Helper()

	reward, err := problementity.BuildRewardSnapshot(problementity.RewardFacts{
		Difficulty: problementity.DifficultyRewardFact{
			ID:      uuid.MustParse("00000000-0000-0000-0000-000000000203"),
			Version: 1, Name: "Medium", Level: 2, BaseExperience: 100,
		},
		Tags: []problementity.TaxonomyFact{{
			ID:      uuid.MustParse("00000000-0000-0000-0000-000000000204"),
			Version: 1, Name: "Sorting",
		}},
		Elements: []problementity.TaxonomyFact{{
			ID:      uuid.MustParse("00000000-0000-0000-0000-000000000205"),
			Version: 1, Name: "Fire", Code: "fire",
		}},
	})
	require.NoError(t, err)
	encoded, err := json.Marshal(reward)
	require.NoError(t, err)
	return reward, encoded
}
