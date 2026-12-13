package db

import (
	"github.com/huynhanx03/judgify/internal/ent/generate"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
)

// ToSubmissionEntity converts Ent Submission model to domain entity.
func ToSubmissionEntity(m *generate.Submission) *entity.Submission {
	if m == nil {
		return nil
	}
	return &entity.Submission{
		ID:                          m.ID,
		ProblemID:                   m.ProblemID,
		UserID:                      m.UserID,
		ContestID:                   m.ContestID,
		ContestProblemID:            m.ContestProblemID,
		ContestScoringPolicyVersion: m.ContestScoringPolicyVersion,
		SubmittedAt:                 m.CreatedAt,
		ContestElapsedMilliseconds:  m.ContestElapsedMs,
		ContestSubmissionSequence:   m.ContestSubmissionSequence,
		Language:                    string(m.Language),
		RuntimeKey:                  m.RuntimeKey,
		SourceCode:                  m.SourceCode,
		Version:                     m.Version,
		IdempotencyKey:              m.IdempotencyKey,
		RequestHash:                 copySubmissionHash(m.RequestHash),
		OriginCID:                   m.OriginCid,
		CreatedAt:                   m.CreatedAt,
		UpdatedAt:                   m.UpdatedAt,
	}
}

func copySubmissionHash(value []byte) [32]byte {
	var checksum [32]byte
	copy(checksum[:], value)
	return checksum
}
