package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	contract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
)

func TestDailyRankingFindReturnsStableEmptyAndMapsEntries(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	repository := &dailyRankingRepositoryFake{entries: []entity.DailyRankingEntry{{
		Board: entity.RankingBoardMetalExperience, Position: 1,
		UserID: userID, Username: "alice", Score: 420,
	}}}
	service, err := NewDailyRankingService(repository)
	require.NoError(t, err)

	response, err := service.Find(context.Background(), entity.RankingBoardMetalExperience)
	require.NoError(t, err)
	require.Equal(t, int(entity.RankingBoardMetalExperience), response.Board)
	require.Equal(t, []contract.DailyRankingItem{{
		Position: 1, UserID: userID, Username: "alice", Score: 420,
	}}, response.Items)
	require.Equal(t, entity.RankingBoardMetalExperience, repository.board)

	repository.entries = nil
	response, err = service.Find(context.Background(), entity.RankingBoardMetalExperience)
	require.NoError(t, err)
	require.NotNil(t, response.Items)
	require.Empty(t, response.Items)
}

func TestDailyRankingFindRejectsInvalidInputAndPreservesRepositoryFailure(t *testing.T) {
	t.Parallel()

	service, err := NewDailyRankingService(&dailyRankingRepositoryFake{})
	require.NoError(t, err)
	_, err = service.Find(nil, entity.RankingBoardTotalExperience)
	require.ErrorIs(t, err, entity.ErrInvalidRankingQuery)
	_, err = service.Find(context.Background(), 0)
	require.ErrorIs(t, err, entity.ErrInvalidRankingQuery)

	storageErr := errors.New("database unavailable")
	repository := &dailyRankingRepositoryFake{err: storageErr}
	service, err = NewDailyRankingService(repository)
	require.NoError(t, err)
	_, err = service.Find(context.Background(), entity.RankingBoardTotalExperience)
	require.ErrorIs(t, err, storageErr)
}

type dailyRankingRepositoryFake struct {
	board   entity.RankingBoard
	entries []entity.DailyRankingEntry
	err     error
}

func (repository *dailyRankingRepositoryFake) Find(_ context.Context, board entity.RankingBoard) ([]entity.DailyRankingEntry, error) {
	repository.board = board
	return repository.entries, repository.err
}

func (*dailyRankingRepositoryFake) Refresh(context.Context, string) error { return nil }
