package http

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	contract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
)

func TestDailyRankingHandlerValidatesBoardAndMapsPublicResponse(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	service := &dailyRankingServiceFake{response: &contract.DailyRankingResponse{
		Board: int(entity.RankingBoardFireExperience),
		Items: []contract.DailyRankingItem{{
			Position: 1, UserID: userID, Username: "alice", Score: 125,
		}},
	}}
	handler := NewDailyRankingHandler(service)

	_, err := handler.Find(context.Background(), nil)
	require.Error(t, err)
	_, err = handler.Find(context.Background(), &findDailyRankingRequest{Board: 8})
	require.Error(t, err)
	require.Equal(t, 0, service.calls, "invalid boards must not reach the service")

	response, err := handler.Find(context.Background(), &findDailyRankingRequest{
		Board: int(entity.RankingBoardFireExperience),
	})
	require.NoError(t, err)
	require.Equal(t, entity.RankingBoardFireExperience, service.board)
	require.Equal(t, int(entity.RankingBoardFireExperience), response.Board)
	require.Equal(t, []*dailyRankingItemResponse{{
		Position: 1, UserID: userID.String(), Username: "alice", Score: 125,
	}}, response.Items)

	service.err = errors.New("ranking store unavailable")
	_, err = handler.Find(context.Background(), &findDailyRankingRequest{
		Board: int(entity.RankingBoardFireExperience),
	})
	require.ErrorIs(t, err, service.err)
}

type dailyRankingServiceFake struct {
	response *contract.DailyRankingResponse
	board    entity.RankingBoard
	calls    int
	err      error
}

func (service *dailyRankingServiceFake) Find(_ context.Context, board entity.RankingBoard) (*contract.DailyRankingResponse, error) {
	service.calls++
	service.board = board
	return service.response, service.err
}
