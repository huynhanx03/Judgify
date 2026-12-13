package db

import (
	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/contest/domain"
)

func contestStateID(state domain.ContestState) int {
	switch state {
	case domain.ContestDraft:
		return constant.ContestStatusDraftID
	case domain.ContestUpcoming:
		return constant.ContestStatusUpcomingID
	case domain.ContestRunning:
		return constant.ContestStatusRunningID
	case domain.ContestEnded:
		return constant.ContestStatusEndedID
	case domain.ContestCancelled:
		return constant.ContestStatusCancelledID
	default:
		return 0
	}
}

func contestStateFromID(id int) domain.ContestState {
	switch id {
	case constant.ContestStatusDraftID:
		return domain.ContestDraft
	case constant.ContestStatusUpcomingID:
		return domain.ContestUpcoming
	case constant.ContestStatusRunningID:
		return domain.ContestRunning
	case constant.ContestStatusEndedID:
		return domain.ContestEnded
	case constant.ContestStatusCancelledID:
		return domain.ContestCancelled
	default:
		return ""
	}
}

func registrationStatusID(status domain.RegistrationStatus) int {
	switch status {
	case domain.RegistrationRegistered:
		return constant.ContestRegistrationStatusRegisteredID
	case domain.RegistrationWithdrawn:
		return constant.ContestRegistrationStatusWithdrawnID
	case domain.RegistrationBanned:
		return constant.ContestRegistrationStatusBannedID
	default:
		return 0
	}
}

func registrationStatusFromID(id int) domain.RegistrationStatus {
	switch id {
	case constant.ContestRegistrationStatusRegisteredID:
		return domain.RegistrationRegistered
	case constant.ContestRegistrationStatusWithdrawnID:
		return domain.RegistrationWithdrawn
	case constant.ContestRegistrationStatusBannedID:
		return domain.RegistrationBanned
	default:
		return ""
	}
}
