package domain

import (
	"time"

	"github.com/google/uuid"
)

// ProblemDifficulty holds difficulty data loaded via problem edges.
type ProblemDifficulty struct {
	ID          uuid.UUID
	Name        string
	Level       int
	ExpReward   int64
	Description string
	Version     int64
}

// Problem represents a programming problem.
type Problem struct {
	ID               uuid.UUID          `json:"id"`
	TenantID         uuid.UUID          `json:"tenant_id"`
	Version          int64              `json:"version"`
	Status           int                `json:"status"`
	Title            string             `json:"title"`
	Description      string             `json:"description"`
	DifficultyID     uuid.UUID          `json:"difficulty_id"`
	Difficulty       *ProblemDifficulty `json:"-"`
	CPUTimeLimitMs   int                `json:"cpu_time_limit_ms"`
	WallTimeLimitMs  int                `json:"wall_time_limit_ms"`
	MemoryLimitKb    int                `json:"memory_limit_kb"`
	OutputLimitBytes int                `json:"output_limit_bytes"`
	ProcessLimit     int                `json:"process_limit"`
	AuthorID         uuid.UUID          `json:"author_id"`
	SubmissionCount  int64              `json:"submission_count"`
	AcceptedCount    int64              `json:"accepted_count"`
	IsSolved         *bool              `json:"is_solved,omitempty"`
	Tags             []Tag              `json:"-"`
	CreatedAt        time.Time          `json:"created_at"`
	UpdatedAt        time.Time          `json:"updated_at"`
}
