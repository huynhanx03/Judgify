package contract

import "github.com/google/uuid"

// StandingResponse represents a user's standing in the leaderboard.
type StandingResponse struct {
	Rank           int
	UserID         uuid.UUID
	Username       string
	Score          int
	PenaltySeconds int
	ProblemResults map[string]any
}

// StandingsResponse contains the current live contest standings.
type StandingsResponse struct {
	ContestID         uuid.UUID
	ProjectionVersion int64
	LastCursor        string
	Items             []*StandingResponse
}

// SelfStandingResponse exposes only the authenticated caller's row.
type SelfStandingResponse struct {
	ContestID         uuid.UUID
	ProjectionVersion int64
	LastCursor        string
	Item              *StandingResponse
}
