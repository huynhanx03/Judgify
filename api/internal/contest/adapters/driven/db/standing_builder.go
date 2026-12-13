package db

import (
	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/ent/generate"
)

// BuildCreateStanding builds the create mutation for ContestStanding.
func BuildCreateStanding(client *generate.Client, e *entity.ContestStanding) *generate.ContestStandingCreate {
	b := client.ContestStanding.Create().
		SetContestID(e.ContestID).
		SetUserID(e.UserID).
		SetScore(e.Score).
		SetPenaltySeconds(e.PenaltySeconds).
		SetNillableLastAcceptedElapsedMs(e.LastAcceptedElapsedMS).
		SetVersion(standingVersion(e.Version))
	return b
}

func standingVersion(value int64) int64 {
	if value < 1 {
		return 1
	}
	return value
}

// BuildUpdateStanding builds the update mutation for ContestStanding.
func BuildUpdateStanding(client *generate.Client, e *entity.ContestStanding) *generate.ContestStandingUpdateOne {
	b := client.ContestStanding.UpdateOneID(e.ID).
		SetScore(e.Score).
		SetPenaltySeconds(e.PenaltySeconds).
		SetNillableLastAcceptedElapsedMs(e.LastAcceptedElapsedMS)
	if e.LastAcceptedElapsedMS == nil {
		b.ClearLastAcceptedElapsedMs()
	}
	return b
}
