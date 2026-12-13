package usecase

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	entity "github.com/huynhanx03/judgify/internal/submission/domain"
)

var ErrInvalidSolvedStatePlan = errors.New(
	"submission finalization: invalid solved-state plan",
)

// AcceptedSolveCandidate is the earliest active Accepted runResult selected
// by persistence in deterministic (submitted_at, submission_id) order.
type AcceptedSolveCandidate struct {
	SubmissionID        uuid.UUID
	RunID               uuid.UUID
	RunNumber           int64
	ProblemVersionID    uuid.UUID
	RewardFacts         json.RawMessage
	RewardFactsChecksum [32]byte
	SolvedAt            time.Time
}

// DesiredSolveSelection converts the database-selected Accepted candidate into
// the domain target. A nil candidate means no active Accepted runResult.
func DesiredSolveSelection(
	candidate *AcceptedSolveCandidate,
) (entity.SolveSelection, error) {
	if candidate == nil {
		return entity.SolveSelection{Status: entity.SolveUnsolved}, nil
	}
	if candidate.SubmissionID == uuid.Nil || candidate.RunID == uuid.Nil ||
		candidate.RunNumber < 1 ||
		candidate.ProblemVersionID == uuid.Nil ||
		len(candidate.RewardFacts) == 0 ||
		len(candidate.RewardFacts) > 64<<10 ||
		!json.Valid(candidate.RewardFacts) ||
		candidate.RewardFactsChecksum == ([32]byte{}) ||
		candidate.SolvedAt.IsZero() {
		return entity.SolveSelection{}, ErrInvalidSolvedStatePlan
	}
	submissionID := candidate.SubmissionID
	runID := candidate.RunID
	runNumber := candidate.RunNumber
	problemVersionID := candidate.ProblemVersionID
	rewardChecksum := candidate.RewardFactsChecksum
	solvedAt := candidate.SolvedAt.UTC()
	return entity.SolveSelection{
		Status:              entity.SolveSolved,
		SubmissionID:        &submissionID,
		RunID:               &runID,
		RunNumber:           &runNumber,
		ProblemVersionID:    &problemVersionID,
		RewardFacts:         append(json.RawMessage(nil), candidate.RewardFacts...),
		RewardFactsChecksum: &rewardChecksum,
		SolvedAt:            &solvedAt,
	}, nil
}

// PlanSolvedState creates one contiguous change when any canonical
// projection field changes. Grant identity/provenance survive solved→solved
// pointer movement and are allocated only by unsolved→solved.
func PlanSolvedState(
	current entity.UserProblemSolve,
	desired entity.SolveSelection,
	metadata entity.SolveChangeMetadata,
) (entity.UserProblemSolve, *entity.SolveChange, bool, error) {
	if current.Validate() != nil {
		return entity.UserProblemSolve{}, nil, false, ErrInvalidSolvedStatePlan
	}
	normalized, err := normalizeDesiredSolve(current.Selection, desired)
	if err != nil {
		return entity.UserProblemSolve{}, nil, false, err
	}
	if solveSelectionEqual(current.Selection, normalized) {
		return current, nil, false, nil
	}
	next, change, err := entity.ChangeSolve(current, normalized, metadata)
	if err != nil {
		return entity.UserProblemSolve{}, nil, false, err
	}
	return next, &change, true, nil
}

// SolvedStateChanges lets persistence avoid taking the shared reward timeline
// lock and reading its linearized clock when the canonical projection is
// already identical.
func SolvedStateChanges(
	current entity.UserProblemSolve,
	desired entity.SolveSelection,
) (bool, error) {
	if current.Validate() != nil {
		return false, ErrInvalidSolvedStatePlan
	}
	normalized, err := normalizeDesiredSolve(current.Selection, desired)
	if err != nil {
		return false, err
	}
	return !solveSelectionEqual(current.Selection, normalized), nil
}

func normalizeDesiredSolve(
	current entity.SolveSelection,
	desired entity.SolveSelection,
) (entity.SolveSelection, error) {
	result := cloneServiceSolveSelection(desired)
	switch result.Status {
	case entity.SolveUnsolved:
		if result.SubmissionID != nil || result.RunID != nil ||
			result.RunNumber != nil || result.ProblemVersionID != nil ||
			result.RewardFacts != nil || result.RewardFactsChecksum != nil ||
			result.RewardGrantSourceID != nil || result.RewardProvenance != nil ||
			result.SolvedAt != nil {
			return entity.SolveSelection{}, ErrInvalidSolvedStatePlan
		}
	case entity.SolveSolved:
		if current.Status == entity.SolveSolved {
			result.RewardGrantSourceID = cloneServiceUUID(
				current.RewardGrantSourceID,
			)
			result.RewardProvenance = cloneServiceRewardProvenance(
				current.RewardProvenance,
			)
		}
	default:
		return entity.SolveSelection{}, ErrInvalidSolvedStatePlan
	}
	return result, nil
}

func cloneServiceSolveSelection(
	value entity.SolveSelection,
) entity.SolveSelection {
	result := value
	result.SubmissionID = cloneServiceUUID(value.SubmissionID)
	result.RunID = cloneServiceUUID(value.RunID)
	result.RunNumber = cloneServiceInt64(value.RunNumber)
	result.ProblemVersionID = cloneServiceUUID(value.ProblemVersionID)
	result.RewardFacts = append(json.RawMessage(nil), value.RewardFacts...)
	result.RewardFactsChecksum = cloneServiceChecksum(
		value.RewardFactsChecksum,
	)
	result.RewardGrantSourceID = cloneServiceUUID(
		value.RewardGrantSourceID,
	)
	result.RewardProvenance = cloneServiceRewardProvenance(
		value.RewardProvenance,
	)
	result.SolvedAt = cloneServiceTime(value.SolvedAt)
	return result
}

func solveSelectionEqual(
	left entity.SolveSelection,
	right entity.SolveSelection,
) bool {
	return left.Status == right.Status &&
		serviceUUIDEqual(left.SubmissionID, right.SubmissionID) &&
		serviceUUIDEqual(left.RunID, right.RunID) &&
		serviceInt64Equal(left.RunNumber, right.RunNumber) &&
		serviceUUIDEqual(left.ProblemVersionID, right.ProblemVersionID) &&
		bytes.Equal(left.RewardFacts, right.RewardFacts) &&
		serviceChecksumEqual(
			left.RewardFactsChecksum,
			right.RewardFactsChecksum,
		) &&
		serviceUUIDEqual(
			left.RewardGrantSourceID,
			right.RewardGrantSourceID,
		) &&
		serviceRewardProvenanceEqual(
			left.RewardProvenance,
			right.RewardProvenance,
		) &&
		serviceTimeEqual(left.SolvedAt, right.SolvedAt)
}

func cloneServiceUUID(value *uuid.UUID) *uuid.UUID {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneServiceInt64(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneServiceChecksum(value *[32]byte) *[32]byte {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneServiceRewardProvenance(
	value *entity.RewardProvenance,
) *entity.RewardProvenance {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneServiceTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := value.UTC()
	return &copy
}

func serviceUUIDEqual(left, right *uuid.UUID) bool {
	return left == nil && right == nil ||
		left != nil && right != nil && *left == *right
}

func serviceInt64Equal(left, right *int64) bool {
	return left == nil && right == nil ||
		left != nil && right != nil && *left == *right
}

func serviceChecksumEqual(left, right *[32]byte) bool {
	return left == nil && right == nil ||
		left != nil && right != nil && *left == *right
}

func serviceRewardProvenanceEqual(
	left *entity.RewardProvenance,
	right *entity.RewardProvenance,
) bool {
	return left == nil && right == nil ||
		left != nil && right != nil && *left == *right
}

func serviceTimeEqual(left, right *time.Time) bool {
	return left == nil && right == nil ||
		left != nil && right != nil && left.Equal(*right)
}
