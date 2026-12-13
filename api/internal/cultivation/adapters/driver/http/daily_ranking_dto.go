package http

type findDailyRankingRequest struct {
	Board int `json:"board" validate:"required,min=1,max=7"`
}

type dailyRankingItemResponse struct {
	Position int    `json:"position"`
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Score    int64  `json:"score"`
}

type dailyRankingResponse struct {
	Board int                         `json:"board"`
	Items []*dailyRankingItemResponse `json:"items"`
}
