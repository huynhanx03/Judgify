package http

import (
	"context"

	"github.com/huynhanx03/go-common/pkg/common/apperr"

	contract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

type DailyRankingHandler interface {
	Find(context.Context, *findDailyRankingRequest) (*dailyRankingResponse, error)
}

type dailyRankingHandler struct {
	service ports.DailyRankingService
}

func NewDailyRankingHandler(service ports.DailyRankingService) DailyRankingHandler {
	return &dailyRankingHandler{service: service}
}

func (handler *dailyRankingHandler) Find(
	ctx context.Context,
	request *findDailyRankingRequest,
) (*dailyRankingResponse, error) {
	if request == nil || request.Board < int(entity.RankingBoardTotalExperience) ||
		request.Board > int(entity.RankingBoardCount) {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid ranking board", entity.ErrInvalidRankingQuery)
	}
	result, err := handler.service.Find(ctx, entity.RankingBoard(request.Board))
	if err != nil {
		return nil, err
	}
	return toDailyRankingResponse(result), nil
}

func toDailyRankingResponse(result *contract.DailyRankingResponse) *dailyRankingResponse {
	response := &dailyRankingResponse{
		Board: result.Board,
		Items: make([]*dailyRankingItemResponse, 0, len(result.Items)),
	}
	for _, item := range result.Items {
		response.Items = append(response.Items, &dailyRankingItemResponse{
			Position: item.Position,
			UserID:   item.UserID.String(),
			Username: item.Username,
			Score:    item.Score,
		})
	}
	return response
}
