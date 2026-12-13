package domain

import "github.com/google/uuid"

// ContestStanding represents a user's standing in a contest.
type ContestStanding struct {
	ID                    uuid.UUID
	ContestID             uuid.UUID
	UserID                uuid.UUID
	Username              string
	Score                 int
	PenaltySeconds        int
	ProblemResults        map[string]any
	LastAcceptedElapsedMS *int64
	Version               int64
}
