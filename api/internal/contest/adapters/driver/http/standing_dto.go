package http

type standingContestIDRequest struct {
	ContestID string `uri:"id" validate:"required,uuid"`
}

type standingResponse struct {
	Rank           int            `json:"rank"`
	UserID         string         `json:"user_id"`
	Username       string         `json:"username"`
	Score          int            `json:"score"`
	PenaltySeconds int            `json:"penalty_seconds"`
	ProblemResults map[string]any `json:"problem_results,omitempty"`
}

type standingsResponse struct {
	ContestID         string              `json:"contest_id"`
	ProjectionVersion int64               `json:"projection_version"`
	LastCursor        string              `json:"last_cursor"`
	Items             []*standingResponse `json:"items"`
}

type selfStandingResponse struct {
	ContestID         string            `json:"contest_id"`
	ProjectionVersion int64             `json:"projection_version"`
	LastCursor        string            `json:"last_cursor"`
	Item              *standingResponse `json:"item,omitempty"`
}
