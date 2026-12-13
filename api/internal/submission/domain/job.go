package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidAttemptTransition = errors.New("submission: invalid attempt transition")

type DispatchState string

const (
	DispatchReady     DispatchState = "ready"
	DispatchLeased    DispatchState = "leased"
	DispatchRetryWait DispatchState = "retry_wait"
	DispatchDone      DispatchState = "done"
	DispatchCancelled DispatchState = "cancelled"
	DispatchDead      DispatchState = "dead"
)

type AttemptState string

const (
	AttemptCreated              AttemptState = "created"
	AttemptPreparing            AttemptState = "preparing"
	AttemptCompiling            AttemptState = "compiling"
	AttemptRunning              AttemptState = "running"
	AttemptFinalizing           AttemptState = "finalizing"
	AttemptSucceeded            AttemptState = "succeeded"
	AttemptInfrastructureFailed AttemptState = "infrastructure_failed"
	AttemptLeaseLost            AttemptState = "lease_lost"
	AttemptCancelled            AttemptState = "cancelled"
)

// LeaseTokenHash is the only lease-secret representation repositories may
// persist or compare. The raw capability must never enter a domain record.
type LeaseTokenHash [32]byte

func (hash LeaseTokenHash) Valid() bool { return hash != (LeaseTokenHash{}) }

type RunDispatch struct {
	SubmissionID      uuid.UUID
	RunID             uuid.UUID
	RunNumber         int64
	Lane              string
	OriginCID         string
	OriginTraceparent string
}

type RunAttempt struct {
	ID             uuid.UUID
	SubmissionID   uuid.UUID
	RunNumber      int64
	RunID          uuid.UUID
	AttemptNumber  uint32
	LeaseTokenHash LeaseTokenHash
	WorkerID       uuid.UUID
	WorkerBootID   uuid.UUID
	State          AttemptState
	StartedAt      time.Time
	FinishedAt     *time.Time
}

// TransitionAttemptState keeps infrastructure failures distinct from every
// contestant verdict.
func TransitionAttemptState(current, next AttemptState) (AttemptState, error) {
	valid := false
	switch current {
	case AttemptCreated:
		valid = next == AttemptPreparing || attemptFailureState(next)
	case AttemptPreparing:
		valid = next == AttemptCompiling || attemptFailureState(next)
	case AttemptCompiling:
		valid = next == AttemptRunning || next == AttemptFinalizing || attemptFailureState(next)
	case AttemptRunning:
		valid = next == AttemptFinalizing || attemptFailureState(next)
	case AttemptFinalizing:
		valid = next == AttemptSucceeded || attemptFailureState(next)
	}
	if !valid {
		return "", ErrInvalidAttemptTransition
	}
	return next, nil
}

func attemptFailureState(state AttemptState) bool {
	return state == AttemptInfrastructureFailed || state == AttemptLeaseLost ||
		state == AttemptCancelled
}
