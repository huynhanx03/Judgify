package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestStateMachineAcceptsOnlyClosedSubmissionPhaseEdges(t *testing.T) {
	base := SubmissionState{
		ID: uuid.New(), LatestRunNumber: 1,
		LatestPhase: PhaseQueued, AggregateVersion: 0,
	}
	claimed, err := TransitionPhase(base, 1, PhaseClaimed)
	if err != nil || claimed.LatestPhase != PhaseClaimed || claimed.AggregateVersion != 1 {
		t.Fatalf("queued to claimed = (%+v, %v)", claimed, err)
	}
	compiling, err := TransitionPhase(claimed, 1, PhaseCompiling)
	if err != nil {
		t.Fatalf("claimed to compiling: %v", err)
	}
	finalizing, err := TransitionPhase(compiling, 1, PhaseFinalizing)
	if err != nil {
		t.Fatalf("compile-error path to finalizing: %v", err)
	}
	if _, err := TransitionPhase(finalizing, 1, PhaseRunning); err == nil {
		t.Fatal("finalizing to running was accepted")
	}
	if _, err := TransitionPhase(base, 2, PhaseClaimed); err != ErrStaleRun {
		t.Fatalf("stale run_number error = %v", err)
	}
}

func TestStateRejudgePreservesActiveRunResultThroughSystemErrorAndCancellation(t *testing.T) {
	submissionID := uuid.New()
	activeID := uuid.New()
	activeRunNumber := int64(1)
	activeVerdict := VerdictAccepted
	current := SubmissionState{
		ID: submissionID, LatestRunNumber: 1,
		LatestPhase: PhaseTerminal, LatestOutcome: string(VerdictAccepted),
		ActiveRunNumber: &activeRunNumber, ActiveRunID: &activeID,
		ActiveVerdict: &activeVerdict, AggregateVersion: 7,
	}
	rejudge, err := StartRun(current, 2)
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	systemRunResult := validDomainRunResult(submissionID, 2, VerdictSystemError)
	failed, err := FinishRun(rejudge, RunCompletion{
		RunNumber: 2, Outcome: string(VerdictSystemError), RunResult: &systemRunResult,
	})
	if err != nil {
		t.Fatalf("FinishRun system error: %v", err)
	}
	assertActiveRunResult(t, failed, activeRunNumber, activeID, activeVerdict)
	if failed.LatestRunNumber != 2 || failed.LatestOutcome != string(VerdictSystemError) {
		t.Fatalf("failed latest state = %+v", failed)
	}

	third, err := StartRun(failed, 3)
	if err != nil {
		t.Fatalf("StartRun after failed rejudge: %v", err)
	}
	cancelled, err := FinishRun(third, RunCompletion{RunNumber: 3, Outcome: "cancelled"})
	if err != nil {
		t.Fatalf("FinishRun cancellation: %v", err)
	}
	assertActiveRunResult(t, cancelled, activeRunNumber, activeID, activeVerdict)
}

func TestStateAppliesOnlyBoundContestantRunResult(t *testing.T) {
	submissionID := uuid.New()
	state := SubmissionState{
		ID: submissionID, LatestRunNumber: 1,
		LatestPhase: PhaseFinalizing, AggregateVersion: 3,
	}
	runResult := validDomainRunResult(submissionID, 1, VerdictWrongAnswer)
	next, err := ApplyRunResult(state, runResult)
	if err != nil {
		t.Fatalf("ApplyRunResult: %v", err)
	}
	assertActiveRunResult(t, next, 1, runResult.RunID, VerdictWrongAnswer)
	if next.LatestPhase != PhaseTerminal || next.LatestOutcome != string(VerdictWrongAnswer) {
		t.Fatalf("latest state = %+v", next)
	}

	system := validDomainRunResult(submissionID, 1, VerdictSystemError)
	if _, err := ApplyRunResult(state, system); err == nil {
		t.Fatal("system-error runResult became active")
	}
	foreign := validDomainRunResult(uuid.New(), 1, VerdictSystemError)
	if _, err := FinishRun(state, RunCompletion{
		RunNumber: 1, Outcome: string(VerdictSystemError), RunResult: &foreign,
	}); err == nil {
		t.Fatal("foreign system-error runResult closed the submission")
	}
}

func TestStateRunResultValidationRejectsMissingImmutableProvenance(t *testing.T) {
	valid := validDomainRunResult(uuid.New(), 1, VerdictWrongAnswer)
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid runResult: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*RunResult)
	}{
		{name: "spec checksum", mutate: func(value *RunResult) { value.RunExecutionChecksum = [32]byte{} }},
		{name: "reward checksum", mutate: func(value *RunResult) { value.RewardSnapshotChecksum = [32]byte{} }},
		{name: "reward snapshot", mutate: func(value *RunResult) { value.RewardSnapshot = nil }},
		{name: "runtime provenance", mutate: func(value *RunResult) { value.RuntimeProfileVersion = "" }},
		{name: "image digest", mutate: func(value *RunResult) { value.SandboxImageDigest = "sha256:bad" }},
		{name: "manifest digest", mutate: func(value *RunResult) { value.ArtifactManifestChecksum = "" }},
		{name: "completion time", mutate: func(value *RunResult) { value.CompletedAt = time.Time{} }},
		{name: "correlation", mutate: func(value *RunResult) { value.OriginCID = "" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := valid
			test.mutate(&candidate)
			if err := candidate.Validate(); err == nil {
				t.Fatal("invalid run result was accepted")
			}
		})
	}
}

func TestStateAttemptTransitionsAreClosed(t *testing.T) {
	attemptEdges := [][2]AttemptState{
		{AttemptCreated, AttemptPreparing},
		{AttemptPreparing, AttemptCompiling},
		{AttemptCompiling, AttemptRunning},
		{AttemptCompiling, AttemptFinalizing},
		{AttemptRunning, AttemptFinalizing},
		{AttemptFinalizing, AttemptSucceeded},
		{AttemptRunning, AttemptInfrastructureFailed},
	}
	for _, edge := range attemptEdges {
		if _, err := TransitionAttemptState(edge[0], edge[1]); err != nil {
			t.Errorf("attempt transition %s to %s: %v", edge[0], edge[1], err)
		}
	}
	if _, err := TransitionAttemptState(AttemptSucceeded, AttemptRunning); err == nil {
		t.Fatal("terminal attempt reopened")
	}
}

func TestStateSolveChangesAreContiguousAndPreserveGrantSource(t *testing.T) {
	solve, err := NewUnsolvedSolve(uuid.New(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("NewUnsolvedSolve: %v", err)
	}
	firstEventID := uuid.New()
	firstSelection := validSolvedSelection()
	first, transition, err := ChangeSolve(solve, firstSelection, SolveChangeMetadata{
		EventID: firstEventID, Provenance: SolveChangeLive,
		OccurredAt: time.Now().UTC(), CorrelationID: "cid-first",
	})
	if err != nil {
		t.Fatalf("first ChangeSolve: %v", err)
	}
	if transition.FromVersion != 0 || transition.ToVersion != 1 || first.Version != 1 {
		t.Fatalf("first versions = %d/%d projection=%d", transition.FromVersion, transition.ToVersion, first.Version)
	}
	if *first.Selection.RewardGrantSourceID != firstEventID || transition.EventID != firstEventID {
		t.Fatal("first solve did not use its grant event as the source")
	}

	replacement := validSolvedSelection()
	replacement.RewardGrantSourceID = nil
	replacement.RewardProvenance = nil
	secondEventID := uuid.New()
	second, moved, err := ChangeSolve(first, replacement, SolveChangeMetadata{
		EventID: secondEventID, Provenance: SolveChangeLive,
		OccurredAt: time.Now().UTC().Add(time.Second), CorrelationID: "cid-second",
	})
	if err != nil {
		t.Fatalf("solved-to-solved ChangeSolve: %v", err)
	}
	if moved.FromVersion != 1 || moved.ToVersion != 2 || second.Version != 2 {
		t.Fatalf("second versions = %d/%d projection=%d", moved.FromVersion, moved.ToVersion, second.Version)
	}
	if *second.Selection.RewardGrantSourceID != firstEventID || moved.EventID != secondEventID {
		t.Fatal("solved-to-solved change altered the grant source")
	}
	callerRunID := *replacement.RunID
	*replacement.RunID = uuid.New()
	if *moved.To.RunID != callerRunID || *second.Selection.RunID != callerRunID {
		t.Fatal("returned solve state aliases caller-owned selection pointers")
	}

	unsolved, reversal, err := ChangeSolve(second, SolveSelection{Status: SolveUnsolved}, SolveChangeMetadata{
		EventID: uuid.New(), Provenance: SolveChangeLive,
		OccurredAt: time.Now().UTC().Add(2 * time.Second), CorrelationID: "cid-third",
	})
	if err != nil {
		t.Fatalf("solved-to-unsolved ChangeSolve: %v", err)
	}
	if unsolved.Version != 3 || reversal.FromVersion != 2 || reversal.ToVersion != 3 {
		t.Fatalf("reversal = %+v projection=%+v", reversal, unsolved)
	}
}

func validDomainRunResult(submissionID uuid.UUID, runNumber int64, verdict Verdict) RunResult {
	checksum := [32]byte{1}
	runResult := RunResult{
		SubmissionID: submissionID, RunNumber: runNumber,
		RunID: uuid.New(), ProblemVersionID: uuid.New(), TestsetRevisionID: uuid.New(),
		Verdict: verdict, PassedCount: 0, TotalCount: 1,
		RunExecutionChecksum: checksum, RewardSnapshot: json.RawMessage(`{"checksum":"snapshot"}`),
		RewardSnapshotChecksum: checksum, RuntimeProfileVersion: "v1", CompilerVersion: "v1",
		RuntimeBootstrapVersion: "v1", SupervisorProtocolVersion: "v1",
		SandboxImageDigest:              "sha256:" + strings.Repeat("a", 64),
		ArtifactManifestChecksum:        "sha256:" + strings.Repeat("b", 64),
		ReleaseID:                       "judge-release.test",
		ApprovedReleaseManifestChecksum: "sha256:" + strings.Repeat("c", 64),
		CheckerImplementationChecksum:   "sha256:" + strings.Repeat("d", 64),
		CompletedAt:                     time.Now().UTC(), OriginCID: "cid-test",
	}
	if verdict.Contestant() {
		attemptID := uuid.New()
		runResult.WinningAttemptID = &attemptID
	}
	if verdict == VerdictAccepted {
		runResult.PassedCount = 1
	}
	return runResult
}

func validSolvedSelection() SolveSelection {
	submissionID := uuid.New()
	runID := uuid.New()
	runNumber := int64(1)
	problemRevisionID := uuid.New()
	solvedAt := time.Now().UTC()
	checksum := [32]byte{1}
	return SolveSelection{
		Status: SolveSolved, SubmissionID: &submissionID, RunID: &runID,
		RunNumber: &runNumber, ProblemVersionID: &problemRevisionID,
		RewardFacts:         json.RawMessage(`{"checksum":"reward"}`),
		RewardFactsChecksum: &checksum,
		RewardGrantSourceID: nil, RewardProvenance: nil, SolvedAt: &solvedAt,
	}
}

func assertActiveRunResult(
	t *testing.T,
	state SubmissionState,
	runNumber int64,
	runID uuid.UUID,
	verdict Verdict,
) {
	t.Helper()
	if state.ActiveRunNumber == nil || *state.ActiveRunNumber != runNumber ||
		state.ActiveRunID == nil || *state.ActiveRunID != runID ||
		state.ActiveVerdict == nil || *state.ActiveVerdict != verdict {
		t.Fatalf("active runResult = %+v", state)
	}
}
