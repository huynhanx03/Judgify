package contract

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
)

func TestDecodeSolveRewardChangeAcceptsCanonicalGrant(t *testing.T) {
	event := validSolveRewardEvent(t)
	change, err := DecodeSolveRewardChange(event)
	if err != nil {
		t.Fatalf("DecodeSolveRewardChange() error = %v", err)
	}
	if change.Kind != SolveRewardGrant || change.EventID != event.EventID ||
		change.UserID != event.UserID || change.To.Reward == nil ||
		change.To.Reward.BaseExperience != 100 || change.Digest == ([32]byte{}) {
		t.Fatalf("DecodeSolveRewardChange() = %#v", change)
	}
	if change.From.Reward != nil {
		t.Fatalf("unsolved source has reward = %#v", change.From.Reward)
	}
	if change.To.RewardGrantSourceID == nil ||
		*change.To.RewardGrantSourceID != event.EventID {
		t.Fatalf("grant source = %v, want grant event", change.To.RewardGrantSourceID)
	}
}

func TestDecodeSolveRewardChangeAcceptsReversalAndPointerMove(t *testing.T) {
	grantEvent := validSolveRewardEvent(t)

	reversal := grantEvent
	reversal.EventID = uuid.New()
	reversal.From = grantEvent.To
	reversal.To = submissioncontract.SolveStateV1{Version: 2, Status: "unsolved"}
	decoded, err := DecodeSolveRewardChange(reversal)
	if err != nil || decoded.Kind != SolveRewardReversal || decoded.From.Reward == nil ||
		decoded.To.Reward != nil {
		t.Fatalf("decode reversal = %#v, %v", decoded, err)
	}

	pointerMove := grantEvent
	pointerMove.EventID = uuid.New()
	pointerMove.From = grantEvent.To
	pointerMove.To = grantEvent.To
	pointerMove.To.Version = 2
	pointerMove.To.SubmissionID = uuidPointer(uuid.New())
	pointerMove.To.RunID = uuidPointer(uuid.New())
	pointerMove.To.RunID = uuidPointer(uuid.New())
	pointerMove.To.RunNumber = int64Pointer(2)
	pointerMove.To.ProblemVersionID = uuidPointer(uuid.New())
	decoded, err = DecodeSolveRewardChange(pointerMove)
	if err != nil || decoded.Kind != SolveRewardPointerMove || decoded.From.Reward == nil ||
		decoded.To.Reward == nil || decoded.From.RewardGrantSourceID == nil ||
		decoded.To.RewardGrantSourceID == nil ||
		*decoded.From.RewardGrantSourceID != *decoded.To.RewardGrantSourceID {
		t.Fatalf("decode pointer move = %#v, %v", decoded, err)
	}
}

func TestDecodeSolveRewardChangeRejectsConflictingProvenance(t *testing.T) {
	event := validSolveRewardEvent(t)

	event.To.RewardGrantSourceID = uuidPointer(uuid.New())
	if _, err := DecodeSolveRewardChange(event); err == nil {
		t.Fatal("DecodeSolveRewardChange() accepted a conflicting grant source")
	}

	event = validSolveRewardEvent(t)
	legacy := "legacy_reconstructed"
	event.To.RewardProvenance = &legacy
	if _, err := DecodeSolveRewardChange(event); err == nil {
		t.Fatal("DecodeSolveRewardChange() accepted reconstructed provenance")
	}

	event = validSolveRewardEvent(t)
	event.To.Version = event.From.Version + 2
	if _, err := DecodeSolveRewardChange(event); err == nil {
		t.Fatal("DecodeSolveRewardChange() accepted a version gap inside one event")
	}

	event = validSolveRewardEvent(t)
	event.EventID = uuid.New()
	event.From = event.To
	event.To = event.From
	event.To.Version++
	if _, err := DecodeSolveRewardChange(event); err == nil {
		t.Fatal("DecodeSolveRewardChange() accepted a no-op solved pointer move")
	}
}

func validSolveRewardEvent(t *testing.T) submissioncontract.ProblemSolveStatusChangedV1 {
	t.Helper()
	eventID := uuid.New()
	reward := problementity.RewardSnapshot{
		DifficultyID: uuid.New(), DifficultyVersion: 1,
		DifficultyName: "Beginner", DifficultyLevel: 1,
		BaseExperience: 100,
		Tags: problementity.TagSnapshot{
			Items: []problementity.TagSnapshotItem{{TagID: uuid.New(), TagVersion: 1, Name: "Arrays"}},
		},
	}
	checksum, err := reward.ComputeChecksum()
	if err != nil {
		t.Fatalf("ComputeChecksum() error = %v", err)
	}
	reward.Checksum = checksum
	facts, err := json.Marshal(struct {
		DifficultyID          uuid.UUID                      `json:"difficulty_id"`
		DifficultyVersion     int64                          `json:"difficulty_version"`
		DifficultyName        string                         `json:"difficulty_name"`
		DifficultyLevel       int                            `json:"difficulty_level"`
		DifficultyDescription string                         `json:"difficulty_description"`
		BaseExperience        int64                          `json:"base_exp"`
		Tags                  problementity.TagSnapshot      `json:"tags"`
		Elements              *problementity.ElementSnapshot `json:"elements"`
	}{
		DifficultyID: reward.DifficultyID, DifficultyVersion: reward.DifficultyVersion,
		DifficultyName: reward.DifficultyName, DifficultyLevel: reward.DifficultyLevel,
		DifficultyDescription: reward.DifficultyDescription, BaseExperience: reward.BaseExperience,
		Tags: reward.Tags, Elements: reward.Elements,
	})
	if err != nil {
		t.Fatalf("marshal reward facts: %v", err)
	}
	provenance := "live"
	now := time.Date(2026, time.July, 29, 10, 0, 0, 0, time.UTC)
	submissionID, runID, problemRevisionID := uuid.New(), uuid.New(), uuid.New()
	runNumber := int64(1)
	return submissioncontract.ProblemSolveStatusChangedV1{
		EventID: eventID, TenantID: uuid.New(), SolveID: uuid.New(),
		UserID: uuid.New(), ProblemID: uuid.New(), Provenance: "live",
		OccurredAt: now, CorrelationID: "cid-reward-grant",
		From: submissioncontract.SolveStateV1{Version: 0, Status: "unsolved"},
		To: submissioncontract.SolveStateV1{
			Version: 1, Status: "solved", SubmissionID: &submissionID, RunID: &runID,
			RunNumber:        &runNumber,
			ProblemVersionID: &problemRevisionID, RewardGrantSourceID: &eventID,
			RewardProvenance: &provenance, RewardFacts: facts,
			RewardFactsChecksum: stringPointer(hexChecksum(checksum)), SolvedAt: &now,
		},
	}
}

func uuidPointer(value uuid.UUID) *uuid.UUID { return &value }
func int64Pointer(value int64) *int64        { return &value }
func stringPointer(value string) *string     { return &value }
