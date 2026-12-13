package db

import (
	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/ent/generate"
)

// ToRegistrationEntity converts Ent ContestRegistration model to domain entity.
func ToRegistrationEntity(m *generate.ContestRegistration) *entity.ContestRegistration {
	if m == nil {
		return nil
	}
	return &entity.ContestRegistration{
		ID:                      m.ID,
		ContestID:               m.ContestID,
		UserID:                  m.UserID,
		Status:                  registrationStatusFromID(m.StatusID),
		Source:                  entity.RegistrationSource(m.Source),
		Version:                 m.Version,
		OfficialSubmissionCount: m.OfficialSubmissionCount,
		RegisteredAt:            utcTimePointer(m.RegisteredAt),
		WithdrawnAt:             utcTimePointer(m.WithdrawnAt),
		BannedAt:                utcTimePointer(m.BannedAt),
		Reason:                  m.Reason,
		CreatedAt:               m.CreatedAt.UTC(),
		UpdatedAt:               m.UpdatedAt.UTC(),
	}
}
