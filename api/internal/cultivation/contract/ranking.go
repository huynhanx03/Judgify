package contract

import "github.com/google/uuid"

type DailyRankingItem struct {
	Position int
	UserID   uuid.UUID
	Username string
	Score    int64
}

type DailyRankingResponse struct {
	Board int
	Items []DailyRankingItem
}
