package usecase

import (
	"github.com/google/uuid"

	contract "github.com/huynhanx03/judgify/internal/problem/contract"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
)

// ToProblemResult converts a Problem entity to its application projection.
// All nested data (difficulty, tags with elements) comes from the entity — no extra queries.
func ToProblemResult(e *entity.Problem) *contract.ProblemResult {
	if e == nil {
		return nil
	}
	resp := &contract.ProblemResult{
		ID:               e.ID,
		TenantID:         e.TenantID,
		Status:           e.Status,
		Version:          e.Version,
		Title:            e.Title,
		Description:      e.Description,
		DifficultyID:     e.DifficultyID,
		CPUTimeLimitMs:   e.CPUTimeLimitMs,
		WallTimeLimitMs:  e.WallTimeLimitMs,
		MemoryLimitKb:    e.MemoryLimitKb,
		OutputLimitBytes: e.OutputLimitBytes,
		ProcessLimit:     e.ProcessLimit,
		AuthorID:         e.AuthorID,
		SubmissionCount:  e.SubmissionCount,
		AcceptedCount:    e.AcceptedCount,
		IsSolved:         e.IsSolved,
		CreatedAt:        e.CreatedAt,
		UpdatedAt:        e.UpdatedAt,
	}
	if e.SubmissionCount > 0 {
		resp.AcceptanceRate = float64(e.AcceptedCount) * 100.0 / float64(e.SubmissionCount)
	}

	// Map difficulty from entity
	if e.Difficulty != nil {
		resp.Difficulty = &contract.DifficultyResult{
			ID: e.Difficulty.ID, Name: e.Difficulty.Name,
			Level: e.Difficulty.Level, ExpReward: e.Difficulty.ExpReward,
			Description: e.Difficulty.Description,
			Version:     e.Difficulty.Version,
		}
	}

	// Map tags with nested elements from entity
	if e.Tags != nil {
		resp.Tags = make([]*contract.TagResult, len(e.Tags))
		for i, t := range e.Tags {
			resp.Tags[i] = ToTagResult(&t)
		}
	}

	return resp
}

// ToProblemEntityFromCreate converts a CreateProblemCommand to a Problem entity.
func ToProblemEntityFromCreate(
	authorID uuid.UUID,
	req *contract.CreateProblemCommand,
) (*entity.Problem, error) {
	e := &entity.Problem{
		Title:        req.Title,
		Description:  req.Description,
		DifficultyID: req.DifficultyID,
		AuthorID:     authorID,
		// The initial row is a private authoring shell. The first complete
		// authoring save creates its immutable version and publishes it.
		Status: problemcontract.StatusArchived,
	}
	if req.CPUTimeLimitMs != nil {
		e.CPUTimeLimitMs = *req.CPUTimeLimitMs
	} else {
		e.CPUTimeLimitMs = problemcontract.DefaultCPUTimeLimitMilliseconds
	}
	if req.MemoryLimitKb != nil {
		e.MemoryLimitKb = *req.MemoryLimitKb
	} else {
		e.MemoryLimitKb = problemcontract.DefaultMemoryLimitKilobytes
	}
	e.WallTimeLimitMs = problemcontract.DefaultWallTimeLimitMilliseconds
	e.OutputLimitBytes = problemcontract.DefaultOutputLimitBytes
	e.ProcessLimit = problemcontract.DefaultProcessLimit
	return e, nil
}
