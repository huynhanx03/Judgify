package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	contract "github.com/huynhanx03/judgify/internal/contest/contract"
)

func TestToStandingsResponseSerializesBoundaryIDs(t *testing.T) {
	t.Parallel()

	contestID := uuid.New()
	userID := uuid.New()
	response := toStandingsResponse(&contract.StandingsResponse{
		ContestID:         contestID,
		ProjectionVersion: 3,
		LastCursor:        "cursor",
		Items: []*contract.StandingResponse{{
			Rank:           1,
			UserID:         userID,
			Username:       "alice",
			Score:          2,
			PenaltySeconds: 42,
			ProblemResults: map[string]any{"a": "accepted"},
		}},
	})

	require.Equal(t, contestID.String(), response.ContestID)
	require.Equal(t, int64(3), response.ProjectionVersion)
	require.Len(t, response.Items, 1)
	require.Equal(t, userID.String(), response.Items[0].UserID)
	require.Equal(t, "accepted", response.Items[0].ProblemResults["a"])
}

func TestToSelfStandingResponseKeepsAbsentStandingAbsent(t *testing.T) {
	t.Parallel()

	contestID := uuid.New()
	response := toSelfStandingResponse(&contract.SelfStandingResponse{
		ContestID:         contestID,
		ProjectionVersion: 4,
		LastCursor:        "cursor",
	})

	require.Equal(t, contestID.String(), response.ContestID)
	require.Nil(t, response.Item)
}
