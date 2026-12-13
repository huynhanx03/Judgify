// Package contract defines Cultivation's transport-independent interpretation
// of canonical solve changes. Broker and outbox mechanics stay outside this
// package; every accepted value is complete enough for deterministic replay.
package contract

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	commonjson "github.com/huynhanx03/go-common/pkg/encoding/json"
	"github.com/huynhanx03/judgify/internal/platform/correlation"

	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
)

const maximumRewardFactsBytes = 64 << 10

var ErrInvalidSolveRewardChange = errors.New("cultivation: invalid solve reward change")

type SolveRewardChangeKind string

const (
	SolveRewardGrant       SolveRewardChangeKind = "grant"
	SolveRewardReversal    SolveRewardChangeKind = "reversal"
	SolveRewardPointerMove SolveRewardChangeKind = "pointer_move"
)

// SolveRewardState is a validated immutable side of a solve change.
// Reward is nil exactly when Status is unsolved.
type SolveRewardState struct {
	Version             int64
	Status              string
	SubmissionID        *uuid.UUID
	RunID               *uuid.UUID
	RunNumber           *int64
	ProblemVersionID    *uuid.UUID
	RewardGrantSourceID *uuid.UUID
	RewardProvenance    *string
	Reward              *problementity.RewardSnapshot
	SolvedAt            *time.Time
}

// SolveRewardChange is the normalized immutable authority consumed by the
// progression projector. Digest binds every state pointer plus the checksummed
// reward facts, so stale duplicates can be distinguished from conflicts.
type SolveRewardChange struct {
	EventID       uuid.UUID
	TenantID      uuid.UUID
	SolveID       uuid.UUID
	UserID        uuid.UUID
	ProblemID     uuid.UUID
	Kind          SolveRewardChangeKind
	From          SolveRewardState
	To            SolveRewardState
	Provenance    string
	OccurredAt    time.Time
	CorrelationID string
	Digest        [32]byte
}

func DecodeSolveRewardChange(
	event submissioncontract.ProblemSolveStatusChangedV1,
) (SolveRewardChange, error) {
	if event.EventID == uuid.Nil || event.TenantID == uuid.Nil ||
		event.SolveID == uuid.Nil || event.UserID == uuid.Nil ||
		event.ProblemID == uuid.Nil || event.Provenance != "live" ||
		event.OccurredAt.IsZero() || correlation.Validate(event.CorrelationID) != nil {
		return SolveRewardChange{}, ErrInvalidSolveRewardChange
	}
	from, err := decodeSolveRewardState(event.From)
	if err != nil {
		return SolveRewardChange{}, err
	}
	to, err := decodeSolveRewardState(event.To)
	if err != nil {
		return SolveRewardChange{}, err
	}
	if to.Version != from.Version+1 {
		return SolveRewardChange{}, ErrInvalidSolveRewardChange
	}

	kind, err := changeKind(event.EventID, from, to)
	if err != nil {
		return SolveRewardChange{}, err
	}
	change := SolveRewardChange{
		EventID: event.EventID, TenantID: event.TenantID,
		SolveID: event.SolveID, UserID: event.UserID, ProblemID: event.ProblemID,
		Kind: kind, From: from, To: to, Provenance: event.Provenance,
		OccurredAt: event.OccurredAt.UTC(), CorrelationID: event.CorrelationID,
	}
	digest, err := changeDigest(change)
	if err != nil || digest == ([32]byte{}) {
		return SolveRewardChange{}, ErrInvalidSolveRewardChange
	}
	change.Digest = digest
	return change, nil
}

func decodeSolveRewardState(wire submissioncontract.SolveStateV1) (SolveRewardState, error) {
	if wire.Version < 0 || (wire.Status != "solved" && wire.Status != "unsolved") {
		return SolveRewardState{}, ErrInvalidSolveRewardChange
	}
	state := SolveRewardState{
		Version: wire.Version, Status: wire.Status,
		SubmissionID: cloneUUID(wire.SubmissionID), RunID: cloneUUID(wire.RunID),
		RunNumber: cloneInt64(wire.RunNumber), ProblemVersionID: cloneUUID(wire.ProblemVersionID),
		RewardGrantSourceID: cloneUUID(wire.RewardGrantSourceID),
		RewardProvenance:    cloneString(wire.RewardProvenance), SolvedAt: cloneTime(wire.SolvedAt),
	}
	if wire.Status == "unsolved" {
		if wire.SubmissionID != nil || wire.RunID != nil || wire.RunNumber != nil ||
			wire.ProblemVersionID != nil || wire.RewardGrantSourceID != nil ||
			wire.RewardProvenance != nil || !emptyRewardFacts(wire.RewardFacts) ||
			wire.RewardFactsChecksum != nil || wire.SolvedAt != nil {
			return SolveRewardState{}, ErrInvalidSolveRewardChange
		}
		return state, nil
	}
	if nilOrZeroUUID(wire.SubmissionID) || nilOrZeroUUID(wire.RunID) ||
		wire.RunNumber == nil || *wire.RunNumber < 1 ||
		nilOrZeroUUID(wire.ProblemVersionID) || nilOrZeroUUID(wire.RewardGrantSourceID) ||
		wire.RewardProvenance == nil || *wire.RewardProvenance != "live" ||
		wire.RewardFactsChecksum == nil || wire.SolvedAt == nil || wire.SolvedAt.IsZero() {
		return SolveRewardState{}, ErrInvalidSolveRewardChange
	}
	reward, err := decodeImmutableRewardFacts(wire.RewardFacts, *wire.RewardFactsChecksum)
	if err != nil {
		return SolveRewardState{}, err
	}
	state.Reward = &reward
	solvedAt := wire.SolvedAt.UTC()
	state.SolvedAt = &solvedAt
	return state, nil
}

func changeKind(
	eventID uuid.UUID,
	from SolveRewardState,
	to SolveRewardState,
) (SolveRewardChangeKind, error) {
	switch {
	case from.Status == "unsolved" && to.Status == "solved":
		if to.RewardGrantSourceID == nil || *to.RewardGrantSourceID != eventID {
			return "", ErrInvalidSolveRewardChange
		}
		return SolveRewardGrant, nil
	case from.Status == "solved" && to.Status == "unsolved":
		return SolveRewardReversal, nil
	case from.Status == "solved" && to.Status == "solved":
		if from.RewardGrantSourceID == nil || to.RewardGrantSourceID == nil ||
			*from.RewardGrantSourceID != *to.RewardGrantSourceID ||
			from.RewardProvenance == nil || to.RewardProvenance == nil ||
			*from.RewardProvenance != *to.RewardProvenance ||
			sameSolveRewardSelection(from, to) {
			return "", ErrInvalidSolveRewardChange
		}
		return SolveRewardPointerMove, nil
	default:
		return "", ErrInvalidSolveRewardChange
	}
}

func sameSolveRewardSelection(left, right SolveRewardState) bool {
	if left.Reward == nil || right.Reward == nil ||
		left.SubmissionID == nil || right.SubmissionID == nil ||
		left.RunID == nil || right.RunID == nil ||
		left.RunNumber == nil || right.RunNumber == nil ||
		left.ProblemVersionID == nil || right.ProblemVersionID == nil ||
		left.RewardGrantSourceID == nil || right.RewardGrantSourceID == nil ||
		left.RewardProvenance == nil || right.RewardProvenance == nil ||
		left.SolvedAt == nil || right.SolvedAt == nil {
		return false
	}
	return *left.SubmissionID == *right.SubmissionID &&
		((left.RunID == nil && right.RunID == nil) ||
			(left.RunID != nil && right.RunID != nil && *left.RunID == *right.RunID)) &&
		*left.RunID == *right.RunID &&
		*left.RunNumber == *right.RunNumber &&
		*left.ProblemVersionID == *right.ProblemVersionID &&
		*left.RewardGrantSourceID == *right.RewardGrantSourceID &&
		*left.RewardProvenance == *right.RewardProvenance &&
		left.Reward.Checksum == right.Reward.Checksum &&
		left.SolvedAt.Equal(*right.SolvedAt)
}

func decodeImmutableRewardFacts(
	raw stdjson.RawMessage,
	checksumHex string,
) (problementity.RewardSnapshot, error) {
	if len(raw) == 0 || len(raw) > maximumRewardFactsBytes || checksumHex == "" {
		return problementity.RewardSnapshot{}, ErrInvalidSolveRewardChange
	}
	var wire struct {
		DifficultyID          uuid.UUID                      `json:"difficulty_id"`
		DifficultyVersion     int64                          `json:"difficulty_version"`
		DifficultyName        string                         `json:"difficulty_name"`
		DifficultyLevel       int                            `json:"difficulty_level"`
		DifficultyDescription string                         `json:"difficulty_description"`
		BaseExperience        int64                          `json:"base_exp"`
		Tags                  problementity.TagSnapshot      `json:"tags"`
		Elements              *problementity.ElementSnapshot `json:"elements"`
	}
	if err := commonjson.UnmarshalStrictLimit(raw, &wire, maximumRewardFactsBytes); err != nil {
		return problementity.RewardSnapshot{}, fmt.Errorf(
			"%w: decode immutable reward facts: %v",
			ErrInvalidSolveRewardChange,
			err,
		)
	}
	checksum, err := decodeChecksum(checksumHex)
	if err != nil {
		return problementity.RewardSnapshot{}, err
	}
	reward := problementity.RewardSnapshot{
		DifficultyID:          wire.DifficultyID,
		DifficultyVersion:     wire.DifficultyVersion,
		DifficultyName:        wire.DifficultyName,
		DifficultyLevel:       wire.DifficultyLevel,
		DifficultyDescription: wire.DifficultyDescription,
		BaseExperience:        wire.BaseExperience,
		Tags:                  wire.Tags,
		Elements:              wire.Elements,
		Checksum:              checksum,
	}
	if reward.Validate() != nil {
		return problementity.RewardSnapshot{}, ErrInvalidSolveRewardChange
	}
	return reward, nil
}

func changeDigest(value SolveRewardChange) ([32]byte, error) {
	type stateDocument struct {
		Version             int64      `json:"version"`
		Status              string     `json:"status"`
		SubmissionID        *uuid.UUID `json:"submission_id"`
		RunID               *uuid.UUID `json:"run_id"`
		RunNumber           *int64     `json:"run_number"`
		ProblemVersionID    *uuid.UUID `json:"problem_version_id"`
		RewardGrantSourceID *uuid.UUID `json:"reward_grant_source_id"`
		RewardProvenance    *string    `json:"reward_provenance"`
		RewardChecksum      string     `json:"reward_checksum"`
		SolvedAt            *time.Time `json:"solved_at"`
	}
	state := func(input SolveRewardState) stateDocument {
		checksum := ""
		if input.Reward != nil {
			checksum = hexChecksum(input.Reward.Checksum)
		}
		return stateDocument{
			Version: input.Version, Status: input.Status,
			SubmissionID: input.SubmissionID, RunID: input.RunID,
			RunNumber: input.RunNumber, ProblemVersionID: input.ProblemVersionID,
			RewardGrantSourceID: input.RewardGrantSourceID,
			RewardProvenance:    input.RewardProvenance, RewardChecksum: checksum,
			SolvedAt: input.SolvedAt,
		}
	}
	document := struct {
		Domain        string                `json:"domain"`
		EventID       uuid.UUID             `json:"event_id"`
		TenantID      uuid.UUID             `json:"tenant_id"`
		SolveID       uuid.UUID             `json:"solve_id"`
		UserID        uuid.UUID             `json:"user_id"`
		ProblemID     uuid.UUID             `json:"problem_id"`
		Kind          SolveRewardChangeKind `json:"kind"`
		From          stateDocument         `json:"from"`
		To            stateDocument         `json:"to"`
		Provenance    string                `json:"provenance"`
		OccurredAt    time.Time             `json:"occurred_at"`
		CorrelationID string                `json:"correlation_id"`
	}{
		Domain:  "judgify.cultivation.solve-reward-change.v1",
		EventID: value.EventID, TenantID: value.TenantID,
		SolveID: value.SolveID, UserID: value.UserID, ProblemID: value.ProblemID,
		Kind: value.Kind, From: state(value.From), To: state(value.To),
		Provenance: value.Provenance, OccurredAt: value.OccurredAt.UTC(),
		CorrelationID: value.CorrelationID,
	}
	encoded, err := stdjson.Marshal(document)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(encoded), nil
}

func decodeChecksum(value string) ([32]byte, error) {
	var checksum [32]byte
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != len(checksum) {
		return checksum, ErrInvalidSolveRewardChange
	}
	copy(checksum[:], decoded)
	if subtle.ConstantTimeCompare(checksum[:], make([]byte, len(checksum))) == 1 {
		return [32]byte{}, ErrInvalidSolveRewardChange
	}
	return checksum, nil
}

func emptyRewardFacts(value stdjson.RawMessage) bool {
	return len(value) == 0 || string(value) == "null"
}

func nilOrZeroUUID(value *uuid.UUID) bool { return value == nil || *value == uuid.Nil }

func cloneUUID(value *uuid.UUID) *uuid.UUID {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneInt64(value *int64) *int64 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := value.UTC()
	return &cloned
}

func hexChecksum(value [32]byte) string { return hex.EncodeToString(value[:]) }
