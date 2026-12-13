package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

var ErrInvalidRunResult = errors.New("submission: invalid run result")

const MaximumJudgeDiagnosticBytes = 16 << 10

// RunResult is the domain form of immutable run history.
type RunResult struct {
	SubmissionID                    uuid.UUID
	RunNumber                       int64
	RunID                           uuid.UUID
	ProblemVersionID                uuid.UUID
	TestsetRevisionID               uuid.UUID
	Verdict                         Verdict
	PassedCount                     int
	TotalCount                      int
	MaximumTimeMilliseconds         *int
	MaximumMemoryKilobytes          *int
	CompileDiagnosticSummary        *string
	RunExecutionChecksum            [32]byte
	RewardSnapshot                  json.RawMessage
	RewardSnapshotChecksum          [32]byte
	RuntimeProfileVersion           string
	CompilerVersion                 string
	RuntimeBootstrapVersion         string
	SupervisorProtocolVersion       string
	SandboxImageDigest              string
	ArtifactManifestChecksum        string
	ReleaseID                       string
	ApprovedReleaseManifestChecksum string
	CheckerImplementationChecksum   string
	WinningAttemptID                *uuid.UUID
	CompletedAt                     time.Time
	OriginCID                       string
}

func (runResult RunResult) Validate() error {
	if runResult.SubmissionID == uuid.Nil || runResult.RunNumber < 1 ||
		runResult.RunID == uuid.Nil ||
		runResult.ProblemVersionID == uuid.Nil || runResult.TestsetRevisionID == uuid.Nil ||
		!runResult.Verdict.Valid() || runResult.PassedCount < 0 ||
		runResult.TotalCount < 0 || runResult.PassedCount > runResult.TotalCount {
		return ErrInvalidRunResult
	}
	if runResult.TotalCount > problemcontract.MaximumTestCases {
		return ErrInvalidRunResult
	}
	if runResult.Verdict == VerdictAccepted &&
		(runResult.TotalCount == 0 || runResult.PassedCount != runResult.TotalCount) {
		return ErrInvalidRunResult
	}
	if runResult.Verdict.Contestant() &&
		(runResult.WinningAttemptID == nil || *runResult.WinningAttemptID == uuid.Nil) {
		return ErrInvalidRunResult
	}
	if runResult.WinningAttemptID != nil && *runResult.WinningAttemptID == uuid.Nil {
		return ErrInvalidRunResult
	}
	if runResult.MaximumTimeMilliseconds != nil &&
		(*runResult.MaximumTimeMilliseconds < 0 ||
			*runResult.MaximumTimeMilliseconds > 24*60*60*1_000) {
		return ErrInvalidRunResult
	}
	if runResult.MaximumMemoryKilobytes != nil &&
		(*runResult.MaximumMemoryKilobytes < 0 ||
			*runResult.MaximumMemoryKilobytes > problemcontract.MaximumMemoryLimitKilobytes) {
		return ErrInvalidRunResult
	}
	if runResult.CompileDiagnosticSummary != nil &&
		!validJudgeDiagnostic(*runResult.CompileDiagnosticSummary) {
		return ErrInvalidRunResult
	}
	if runResult.RunExecutionChecksum == ([32]byte{}) ||
		runResult.RewardSnapshotChecksum == ([32]byte{}) ||
		len(runResult.RewardSnapshot) == 0 || len(runResult.RewardSnapshot) > 64<<10 ||
		!json.Valid(runResult.RewardSnapshot) ||
		!jsonObject(runResult.RewardSnapshot) ||
		!validProvenanceText(runResult.RuntimeProfileVersion, 128) ||
		!validProvenanceText(runResult.CompilerVersion, 128) ||
		!validProvenanceText(runResult.RuntimeBootstrapVersion, 128) ||
		!validProvenanceText(runResult.SupervisorProtocolVersion, 128) ||
		!validSHA256Digest(runResult.SandboxImageDigest) ||
		!validSHA256Digest(runResult.ArtifactManifestChecksum) ||
		!validProvenanceText(runResult.ReleaseID, 128) ||
		!validSHA256Digest(runResult.ApprovedReleaseManifestChecksum) ||
		!validSHA256Digest(runResult.CheckerImplementationChecksum) ||
		runResult.CompletedAt.IsZero() || !validProvenanceText(runResult.OriginCID, 128) {
		return ErrInvalidRunResult
	}
	return nil
}

func (runResult RunResult) BecameActive() bool {
	return runResult.Verdict.Contestant()
}

func jsonObject(value json.RawMessage) bool {
	var object map[string]json.RawMessage
	return json.Unmarshal(value, &object) == nil && object != nil
}

func validSHA256Digest(value string) bool {
	if len(value) != 71 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	for _, character := range value[len("sha256:"):] {
		if !bytes.ContainsRune([]byte("0123456789abcdef"), character) {
			return false
		}
	}
	return true
}

func validProvenanceText(value string, maximumBytes int) bool {
	if strings.TrimSpace(value) == "" || len(value) > maximumBytes || !utf8.ValidString(value) {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) || unicode.In(character, unicode.Cf) {
			return false
		}
	}
	return true
}

func validJudgeDiagnostic(value string) bool {
	if len(value) == 0 || len(value) > MaximumJudgeDiagnosticBytes || !utf8.ValidString(value) {
		return false
	}
	for _, character := range value {
		if character != '\n' && character != '\r' && character != '\t' &&
			(unicode.IsControl(character) || unicode.In(character, unicode.Cf)) {
			return false
		}
	}
	return true
}
