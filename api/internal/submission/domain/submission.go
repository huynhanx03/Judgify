package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/pkg/judging"
)

// Phase describes only the newest run_number's execution lifecycle.
type Phase string

const (
	PhaseQueued     Phase = "queued"
	PhaseClaimed    Phase = "claimed"
	PhaseCompiling  Phase = "compiling"
	PhaseRunning    Phase = "running"
	PhaseFinalizing Phase = "finalizing"
	PhaseTerminal   Phase = "terminal"
	PhaseCancelled  Phase = "cancelled"
)

// Verdict is a closed terminal outcome. SystemError is durable operational
// history but is deliberately not a contestant verdict.
type Verdict string

const (
	VerdictAccepted             Verdict = "accepted"
	VerdictWrongAnswer          Verdict = "wrong_answer"
	VerdictCompileError         Verdict = "compile_error"
	VerdictRuntimeError         Verdict = "runtime_error"
	VerdictTimeLimitExceeded    Verdict = "time_limit_exceeded"
	VerdictMemoryLimitExceeded  Verdict = "memory_limit_exceeded"
	VerdictProcessLimitExceeded Verdict = "process_limit_exceeded"
	VerdictOutputLimitExceeded  Verdict = "output_limit_exceeded"
	VerdictSystemError          Verdict = "system_error"
)

var (
	ErrInvalidSubmissionState = errors.New("submission: invalid aggregate state")
	ErrInvalidStateTransition = errors.New("submission: invalid state transition")
	ErrStaleRun               = errors.New("submission: stale run_number")
)

// SubmissionState is the optimistic state-transition surface. Latest work
// and the active contestant runResult are intentionally separate.
type SubmissionState struct {
	ID               uuid.UUID
	LatestRunNumber  int64
	LatestPhase      Phase
	LatestOutcome    string
	ActiveRunNumber  *int64
	ActiveRunID      *uuid.UUID
	ActiveVerdict    *Verdict
	AggregateVersion int64
}

// RunCompletion closes one run_number. Contestant outcomes carry their
// immutable runResult; system error and cancellation never become active.
type RunCompletion struct {
	RunNumber int64
	Outcome   string
	RunResult *RunResult
}

func (phase Phase) valid() bool {
	switch phase {
	case PhaseQueued, PhaseClaimed, PhaseCompiling, PhaseRunning,
		PhaseFinalizing, PhaseTerminal, PhaseCancelled:
		return true
	default:
		return false
	}
}

func (verdict Verdict) Valid() bool {
	switch verdict {
	case VerdictAccepted, VerdictWrongAnswer, VerdictCompileError,
		VerdictRuntimeError, VerdictTimeLimitExceeded,
		VerdictMemoryLimitExceeded, VerdictProcessLimitExceeded,
		VerdictOutputLimitExceeded, VerdictSystemError:
		return true
	default:
		return false
	}
}

func (verdict Verdict) Contestant() bool {
	return verdict.Valid() && verdict != VerdictSystemError
}

func (state SubmissionState) Validate() error {
	if state.ID == uuid.Nil || state.LatestRunNumber < 1 || !state.LatestPhase.valid() ||
		state.AggregateVersion < 0 {
		return ErrInvalidSubmissionState
	}
	terminal := state.LatestPhase == PhaseTerminal
	cancelled := state.LatestPhase == PhaseCancelled
	switch {
	case terminal:
		outcome := Verdict(state.LatestOutcome)
		if !outcome.Valid() {
			return ErrInvalidSubmissionState
		}
	case cancelled:
		if state.LatestOutcome != "cancelled" {
			return ErrInvalidSubmissionState
		}
	case state.LatestOutcome != "":
		return ErrInvalidSubmissionState
	}
	activeCount := 0
	if state.ActiveRunNumber != nil {
		activeCount++
	}
	if state.ActiveRunID != nil {
		activeCount++
	}
	if state.ActiveVerdict != nil {
		activeCount++
	}
	if activeCount != 0 && activeCount != 3 {
		return ErrInvalidSubmissionState
	}
	if activeCount == 3 && (*state.ActiveRunNumber < 1 ||
		*state.ActiveRunNumber > state.LatestRunNumber ||
		*state.ActiveRunID == uuid.Nil || !state.ActiveVerdict.Contestant()) {
		return ErrInvalidSubmissionState
	}
	return nil
}

// StartRun creates only the next contiguous run_number and preserves
// the previously active runResult during a rejudge.
func StartRun(current SubmissionState, runNumber int64) (SubmissionState, error) {
	if current.ID == uuid.Nil || current.AggregateVersion < 0 ||
		runNumber < 1 || runNumber != current.LatestRunNumber+1 {
		return SubmissionState{}, ErrInvalidStateTransition
	}
	if current.LatestRunNumber > 0 {
		if err := current.Validate(); err != nil {
			return SubmissionState{}, err
		}
		if current.LatestPhase != PhaseTerminal && current.LatestPhase != PhaseCancelled {
			return SubmissionState{}, ErrInvalidStateTransition
		}
	} else if current.LatestPhase != "" || current.LatestOutcome != "" ||
		current.ActiveRunNumber != nil || current.ActiveRunID != nil ||
		current.ActiveVerdict != nil {
		return SubmissionState{}, ErrInvalidStateTransition
	}
	next := current
	next.LatestRunNumber = runNumber
	next.LatestPhase = PhaseQueued
	next.LatestOutcome = ""
	next.AggregateVersion++
	return next, next.Validate()
}

// TransitionPhase applies one edge from the closed run state machine.
func TransitionPhase(current SubmissionState, runNumber int64, nextPhase Phase) (SubmissionState, error) {
	if err := current.Validate(); err != nil {
		return SubmissionState{}, err
	}
	if runNumber != current.LatestRunNumber {
		return SubmissionState{}, ErrStaleRun
	}
	if !validPhaseTransition(current.LatestPhase, nextPhase) {
		return SubmissionState{}, fmt.Errorf(
			"%w: %s to %s", ErrInvalidStateTransition, current.LatestPhase, nextPhase,
		)
	}
	next := current
	next.LatestPhase = nextPhase
	next.LatestOutcome = ""
	next.AggregateVersion++
	return next, next.Validate()
}

func validPhaseTransition(from, to Phase) bool {
	switch from {
	case PhaseQueued:
		return to == PhaseClaimed || to == PhaseCancelled
	case PhaseClaimed:
		return to == PhaseCompiling || to == PhaseQueued || to == PhaseCancelled
	case PhaseCompiling:
		return to == PhaseRunning || to == PhaseFinalizing || to == PhaseQueued || to == PhaseCancelled
	case PhaseRunning:
		return to == PhaseFinalizing || to == PhaseQueued || to == PhaseCancelled
	case PhaseFinalizing:
		return to == PhaseQueued || to == PhaseCancelled
	default:
		return false
	}
}

// FinishRun closes cancellation/system-error history without changing
// the active result, or atomically applies a valid contestant runResult.
func FinishRun(current SubmissionState, result RunCompletion) (SubmissionState, error) {
	if err := current.Validate(); err != nil {
		return SubmissionState{}, err
	}
	if result.RunNumber != current.LatestRunNumber {
		return SubmissionState{}, ErrStaleRun
	}
	switch result.Outcome {
	case "cancelled":
		if result.RunResult != nil || current.LatestPhase == PhaseTerminal ||
			current.LatestPhase == PhaseCancelled {
			return SubmissionState{}, ErrInvalidStateTransition
		}
		next := current
		next.LatestPhase = PhaseCancelled
		next.LatestOutcome = "cancelled"
		next.AggregateVersion++
		return next, next.Validate()
	case string(VerdictSystemError):
		if current.LatestPhase == PhaseTerminal || current.LatestPhase == PhaseCancelled {
			return SubmissionState{}, ErrInvalidStateTransition
		}
		if result.RunResult == nil || result.RunResult.SubmissionID != current.ID ||
			result.RunResult.RunNumber != result.RunNumber ||
			result.RunResult.Verdict != VerdictSystemError ||
			result.RunResult.Validate() != nil {
			return SubmissionState{}, ErrInvalidStateTransition
		}
		next := current
		next.LatestPhase = PhaseTerminal
		next.LatestOutcome = string(VerdictSystemError)
		next.AggregateVersion++
		return next, next.Validate()
	default:
		if result.RunResult == nil || result.Outcome != string(result.RunResult.Verdict) {
			return SubmissionState{}, ErrInvalidStateTransition
		}
		return ApplyRunResult(current, *result.RunResult)
	}
}

// ApplyRunResult makes a contestant evaluation active. Infrastructure and
// cancellation outcomes cannot call this path.
func ApplyRunResult(current SubmissionState, runResult RunResult) (SubmissionState, error) {
	if err := current.Validate(); err != nil {
		return SubmissionState{}, err
	}
	if runResult.SubmissionID != current.ID || runResult.RunNumber != current.LatestRunNumber {
		return SubmissionState{}, ErrStaleRun
	}
	if current.LatestPhase != PhaseFinalizing || runResult.Validate() != nil ||
		!runResult.Verdict.Contestant() {
		return SubmissionState{}, ErrInvalidStateTransition
	}
	runNumber := runResult.RunNumber
	runID := runResult.RunID
	verdict := runResult.Verdict
	next := current
	next.LatestPhase = PhaseTerminal
	next.LatestOutcome = string(verdict)
	next.ActiveRunNumber = &runNumber
	next.ActiveRunID = &runID
	next.ActiveVerdict = &verdict
	next.AggregateVersion++
	return next, next.Validate()
}

// Submission represents a code submission for a problem.
type Submission struct {
	ID                          uuid.UUID              `json:"id"`
	ProblemID                   uuid.UUID              `json:"problem_id"`
	UserID                      uuid.UUID              `json:"user_id"`
	ContestID                   *uuid.UUID             `json:"contest_id,omitempty"`
	ContestProblemID            *uuid.UUID             `json:"contest_problem_id,omitempty"`
	ContestScoringPolicyVersion *int64                 `json:"contest_scoring_policy_version,omitempty"`
	SubmittedAt                 time.Time              `json:"submitted_at"`
	ContestElapsedMilliseconds  *int64                 `json:"contest_elapsed_ms,omitempty"`
	ContestSubmissionSequence   *int64                 `json:"contest_submission_sequence,omitempty"`
	Language                    string                 `json:"language"`
	RuntimeKey                  string                 `json:"runtime_key"`
	SourceCode                  string                 `json:"source_code"`
	Version                     int64                  `json:"version"`
	LatestRunNumber             int64                  `json:"latest_run_number"`
	LatestRunPhase              Phase                  `json:"latest_run_phase"`
	LatestRunOutcome            string                 `json:"latest_run_outcome,omitempty"`
	ActiveRunID                 *uuid.UUID             `json:"active_run_id,omitempty"`
	ActiveRunNumber             *int64                 `json:"active_run_number,omitempty"`
	ActiveVerdict               *Verdict               `json:"active_verdict,omitempty"`
	IdempotencyKey              string                 `json:"-"`
	RequestHash                 [32]byte               `json:"-"`
	OriginCID                   string                 `json:"-"`
	LatestRunQueuedAt           time.Time              `json:"latest_run_queued_at"`
	LatestRunStartedAt          *time.Time             `json:"latest_run_started_at,omitempty"`
	LatestRunCompletedAt        *time.Time             `json:"latest_run_completed_at,omitempty"`
	Status                      string                 `json:"status"`
	StatusID                    int                    `json:"status_id"`
	StatusNameKey               string                 `json:"-"`
	StatusDescriptionKey        string                 `json:"-"`
	LatestRunID                 *uuid.UUID             `json:"latest_run_id,omitempty"`
	TestResults                 []SubmissionTestResult `json:"test_results,omitempty"`
	CompletedAt                 *time.Time             `json:"completed_at,omitempty"`
	VerdictVersion              int64                  `json:"verdict_version"`
	PassedCount                 int                    `json:"passed_count"`
	TotalCount                  int                    `json:"total_count"`
	TimeMs                      *int                   `json:"time_ms"`
	MemoryKb                    *int                   `json:"memory_kb"`
	ErrorMessage                *string                `json:"error_message"`
	CreatedAt                   time.Time              `json:"created_at"`
	UpdatedAt                   time.Time              `json:"updated_at"`
}

// SubmissionTestResult is the small, ordered result shown after a run finishes.
type SubmissionTestResult struct {
	TestNumber           int
	Status               string
	StatusID             int
	StatusNameKey        string
	StatusDescriptionKey string
	TimeMs               int
	MemoryKb             int
}

// ValidateSourceCode applies the same byte contract used by persistence and
// the sandbox without coupling the submission domain to either adapter.
func (submission *Submission) ValidateSourceCode() error {
	if submission == nil {
		return &judging.ContentViolation{
			Field: judging.FieldSourceCode, Kind: judging.ViolationRequired,
			MaximumBytes: judging.MaximumSourceCodeBytes,
		}
	}
	return judging.ValidateSourceCode(submission.SourceCode)
}
