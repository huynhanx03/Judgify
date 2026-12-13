package usecase

import (
	"context"

	"github.com/huynhanx03/go-common/pkg/common/apperr"

	contract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

type dailyRankingService struct {
	repository ports.DailyRankingRepository
}

func NewDailyRankingService(repository ports.DailyRankingRepository) (ports.DailyRankingService, error) {
	if repository == nil {
		return nil, entity.ErrInvalidRankingQuery
	}
	return &dailyRankingService{repository: repository}, nil
}

func (service *dailyRankingService) Find(
	ctx context.Context,
	board entity.RankingBoard,
) (*contract.DailyRankingResponse, error) {
	if ctx == nil || !board.Valid() {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid ranking board", entity.ErrInvalidRankingQuery)
	}
	items, err := service.repository.Find(ctx, board)
	if err != nil {
		return nil, err
	}
	response := &contract.DailyRankingResponse{
		Board: int(board), Items: make([]contract.DailyRankingItem, 0, len(items)),
	}
	for _, item := range items {
		response.Items = append(response.Items, contract.DailyRankingItem{
			Position: item.Position,
			UserID:   item.UserID,
			Username: item.Username,
			Score:    item.Score,
		})
	}
	return response, nil
}
