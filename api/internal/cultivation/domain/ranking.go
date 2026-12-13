package domain

import (
	"errors"

	"github.com/google/uuid"
)

type RankingBoard int

const (
	RankingBoardTotalExperience RankingBoard = iota + 1
	RankingBoardContestRating
	RankingBoardMetalExperience
	RankingBoardWoodExperience
	RankingBoardWaterExperience
	RankingBoardFireExperience
	RankingBoardEarthExperience
	RankingBoardCount = RankingBoardEarthExperience
)

var ErrInvalidRankingQuery = errors.New("invalid ranking query")

type DailyRankingEntry struct {
	Board    RankingBoard
	Position int
	UserID   uuid.UUID
	Username string
	Score    int64
}

func (board RankingBoard) Valid() bool {
	return board >= RankingBoardTotalExperience && board <= RankingBoardCount
}
