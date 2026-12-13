package db

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	cultivationcontract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
)

func TestSolveRewardReversalUsesTheOriginalGrantVector(t *testing.T) {
	grantEventID := uuid.New()
	grantEntryID := uuid.New()
	elementID := uuid.New()
	difficultyID := uuid.New()
	tagID := uuid.New()
	rewardRuleID := uuid.New()
	sourceChecksum := [sha256Size]byte{1, 2, 3}
	submissionID := uuid.New()
	runID := uuid.New()
	runNumber := int64(2)
	problemVersionID := uuid.New()
	grantSourceID := grantEventID

	change := cultivationcontract.SolveRewardChange{
		EventID: uuid.New(), SolveID: uuid.New(), UserID: uuid.New(),
		ProblemID: uuid.New(), Kind: cultivationcontract.SolveRewardReversal,
		To: cultivationcontract.SolveRewardState{Version: 4},
		From: cultivationcontract.SolveRewardState{
			Version: 3, Status: "solved", SubmissionID: &submissionID,
			RunID: &runID, RunNumber: &runNumber,
			ProblemVersionID:    &problemVersionID,
			RewardGrantSourceID: &grantSourceID,
			Reward:              &problementity.RewardSnapshot{},
		},
		OccurredAt: time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC),
	}
	grant := storedProgressionGrant{
		ID: grantEntryID, UserID: change.UserID, SourceEventID: grantEventID,
		SourceAggregateID: change.SolveID, SourceVersion: 1,
		Vector: progressionRewardVector{
			TotalExperience: 137,
			Elements:        []progressionElementDelta{{ElementID: elementID, ExpDelta: 91}},
			Difficulties:    []progressionDifficultyDelta{{DifficultyID: difficultyID, SolvedDelta: 1}},
			Tags:            []progressionTagDelta{{TagID: tagID, SolvedDelta: 1}},
			SourceChecksum:  sourceChecksum, RewardRuleRevisionID: rewardRuleID,
			RewardRuleVersion: 8,
		},
	}

	reversal, err := buildSolveRewardReversalVector(change, grant)
	if err != nil {
		t.Fatalf("buildSolveRewardReversalVector() error = %v", err)
	}
	if reversal.TotalExperience != -137 || len(reversal.Elements) != 1 ||
		reversal.Elements[0] != (progressionElementDelta{ElementID: elementID, ExpDelta: -91}) ||
		len(reversal.Difficulties) != 1 ||
		reversal.Difficulties[0] != (progressionDifficultyDelta{DifficultyID: difficultyID, SolvedDelta: -1}) ||
		len(reversal.Tags) != 1 ||
		reversal.Tags[0] != (progressionTagDelta{TagID: tagID, SolvedDelta: -1}) {
		t.Fatalf("reversal vector = %+v, want exact negation of persisted grant", reversal)
	}
	if reversal.SourceChecksum != sourceChecksum ||
		reversal.RewardRuleRevisionID != rewardRuleID || reversal.RewardRuleVersion != 8 {
		t.Fatalf("reversal provenance lost grant identity: %+v", reversal)
	}
	var provenance struct {
		Schema                 string    `json:"schema"`
		EventID                uuid.UUID `json:"event_id"`
		ReversedEntryID        uuid.UUID `json:"reversed_entry_id"`
		ReversedSourceChecksum string    `json:"reversed_source_checksum"`
	}
	if err := json.Unmarshal(reversal.Provenance, &provenance); err != nil {
		t.Fatalf("decode reversal provenance: %v", err)
	}
	if provenance.Schema != "judgify.cultivation.progression-ledger.solve.v3" ||
		provenance.EventID != change.EventID ||
		provenance.ReversedEntryID != grantEntryID ||
		provenance.ReversedSourceChecksum != hex.EncodeToString(sourceChecksum[:]) ||
		strings.Contains(string(reversal.Provenance), "transition_id") {
		t.Fatalf("reversal provenance = %+v", provenance)
	}
}

func TestSolveRewardReversalRejectsInvalidPersistedGrantDeltas(t *testing.T) {
	grant := storedProgressionGrant{
		ID: uuid.New(),
		Vector: progressionRewardVector{
			Elements: []progressionElementDelta{{ElementID: uuid.New(), ExpDelta: -1}},
		},
	}
	change := cultivationcontract.SolveRewardChange{Kind: cultivationcontract.SolveRewardReversal}
	if _, err := buildSolveRewardReversalVector(change, grant); err == nil {
		t.Fatal("buildSolveRewardReversalVector() accepted a negative stored grant delta")
	}
}
