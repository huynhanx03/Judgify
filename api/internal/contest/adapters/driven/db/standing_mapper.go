package db

import (
	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/ent/generate"
)

// ToStandingEntity converts Ent ContestStanding model to domain entity.
func ToStandingEntity(m *generate.ContestStanding) *entity.ContestStanding {
	if m == nil {
		return nil
	}
	e := &entity.ContestStanding{
		ID:                    m.ID,
		ContestID:             m.ContestID,
		UserID:                m.UserID,
		Score:                 m.Score,
		PenaltySeconds:        m.PenaltySeconds,
		LastAcceptedElapsedMS: m.LastAcceptedElapsedMs,
		Version:               m.Version,
	}
	if user, err := m.Edges.UserOrErr(); err == nil && user != nil {
		e.Username = user.Username
	}
	return e
}
