package contract

import (
	"time"

	"github.com/google/uuid"
)

// CreateProblemCommand is the application input for creating a problem.
type CreateProblemCommand struct {
	Title          string
	Description    string
	DifficultyID   uuid.UUID
	CPUTimeLimitMs *int
	MemoryLimitKb  *int
	TagIDs         []uuid.UUID
}

// ProblemResult is the application projection of a problem.
type ProblemResult struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	Status           int
	Version          int64
	Title            string
	Description      string
	DifficultyID     uuid.UUID
	Difficulty       *DifficultyResult
	CPUTimeLimitMs   int
	WallTimeLimitMs  int
	MemoryLimitKb    int
	OutputLimitBytes int
	ProcessLimit     int
	AuthorID         uuid.UUID
	SubmissionCount  int64
	AcceptedCount    int64
	AcceptanceRate   float64
	IsSolved         *bool
	Tags             []*TagResult
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
