package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/testutil"
	contestmocks "github.com/huynhanx03/judgify/internal/testutil/mocks"
)

func newStandingTestEnv(t *testing.T) (
	*standingService,
	*contestmocks.MockStandingRepository,
	*contestmocks.MockContestRepository,
) {
	t.Helper()
	controller := gomock.NewController(t)
	standingRepository := contestmocks.NewMockStandingRepository(controller)
	contestRepository := contestmocks.NewMockContestRepository(controller)
	service := NewStandingService(
		standingRepository,
		contestRepository,
	).(*standingService)
	return service, standingRepository, contestRepository
}

func TestGetStandingsUsesPublicBoundaryAndCanonicalRanking(t *testing.T) {
	service, standings, contests := newStandingTestEnv(t)
	ctx := context.Background()
	contestID := testutil.ID(1)
	contests.EXPECT().GetPublic(ctx, contestID).Return(&entity.Contest{
		ID:                         contestID,
		State:                      entity.ContestRunning,
		StandingsProjectionVersion: 4,
	}, nil)
	standings.EXPECT().FindByContestID(ctx, contestID).Return([]*entity.ContestStanding{
		{ContestID: contestID, UserID: testutil.ID(10), Username: "carol", Score: 3, PenaltySeconds: 500},
		{ContestID: contestID, UserID: testutil.ID(20), Username: "alice", Score: 5, PenaltySeconds: 300},
		{ContestID: contestID, UserID: testutil.ID(30), Username: "bob", Score: 5, PenaltySeconds: 600},
	}, nil)

	response, err := service.GetStandings(ctx, contestID)

	require.NoError(t, err)
	require.Equal(t, contestID, response.ContestID)
	require.Equal(t, int64(4), response.ProjectionVersion)
	require.Equal(t, "4", response.LastCursor)
	require.Len(t, response.Items, 3)
	require.Equal(t, testutil.ID(20), response.Items[0].UserID)
	require.Equal(t, 1, response.Items[0].Rank)
	require.Equal(t, testutil.ID(30), response.Items[1].UserID)
	require.Equal(t, 2, response.Items[1].Rank)
	require.Equal(t, testutil.ID(10), response.Items[2].UserID)
	require.Equal(t, 3, response.Items[2].Rank)
}

func TestGetStandingsDoesNotExposeDraftContest(t *testing.T) {
	service, _, contests := newStandingTestEnv(t)
	contestID := testutil.ID(1)
	notFound := errors.New("contest not found")
	contests.EXPECT().GetPublic(gomock.Any(), contestID).Return(nil, notFound)

	response, err := service.GetStandings(context.Background(), contestID)

	require.Nil(t, response)
	require.ErrorIs(t, err, notFound)
}

func TestGetOfficialStandingsUsesAdminContestBoundary(t *testing.T) {
	service, standings, contests := newStandingTestEnv(t)
	ctx := context.Background()
	contestID := testutil.ID(1)
	contests.EXPECT().Get(ctx, contestID).Return(&entity.Contest{
		ID: contestID, State: entity.ContestDraft, StandingsProjectionVersion: 2,
	}, nil)
	standings.EXPECT().FindByContestID(ctx, contestID).Return([]*entity.ContestStanding{{
		ContestID: contestID, UserID: testutil.ID(10), Score: 1,
	}}, nil)

	response, err := service.GetOfficialStandings(ctx, contestID)

	require.NoError(t, err)
	require.Equal(t, int64(2), response.ProjectionVersion)
	require.Len(t, response.Items, 1)
}

func TestGetMyStandingReturnsOnlyAuthenticatedParticipant(t *testing.T) {
	service, standings, contests := newStandingTestEnv(t)
	ctx := context.Background()
	contestID, userID := testutil.ID(1), testutil.ID(20)
	contests.EXPECT().GetPublic(ctx, contestID).Return(&entity.Contest{
		ID: contestID, State: entity.ContestRunning, StandingsProjectionVersion: 6,
	}, nil)
	standings.EXPECT().FindByContestID(ctx, contestID).Return([]*entity.ContestStanding{
		{ContestID: contestID, UserID: testutil.ID(10), Username: "alice", Score: 2},
		{ContestID: contestID, UserID: userID, Username: "bob", Score: 1},
	}, nil)

	response, err := service.GetMyStanding(ctx, contestID, userID)

	require.NoError(t, err)
	require.Equal(t, int64(6), response.ProjectionVersion)
	require.NotNil(t, response.Item)
	require.Equal(t, userID, response.Item.UserID)
	require.Equal(t, "bob", response.Item.Username)
}

func TestGetFinalStandingsPreservesRepositoryFailure(t *testing.T) {
	service, standings, _ := newStandingTestEnv(t)
	databaseError := errors.New("database unavailable")
	standings.EXPECT().FindByContestID(gomock.Any(), testutil.ID(1)).Return(nil, databaseError)

	response, err := service.GetFinalStandings(context.Background(), testutil.ID(1))

	require.Nil(t, response)
	require.ErrorIs(t, err, databaseError)
}

func TestToRankedStandingResponsesRejectsInvalidProjection(t *testing.T) {
	response, err := toRankedStandingResponses([]*entity.ContestStanding{{
		ContestID: testutil.ID(1), UserID: uuid.Nil,
	}})

	require.Nil(t, response)
	require.ErrorIs(t, err, errInvalidStandingProjection)
}
