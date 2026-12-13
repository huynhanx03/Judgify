package db

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"

	intake "github.com/huynhanx03/judgify/internal/application/workflow/submissionintake"
	"github.com/huynhanx03/judgify/internal/constant"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
)

type SubmissionSnapshotResolver struct {
	client *dbent.EntClient
}

func NewSubmissionSnapshotResolver(
	client *dbent.EntClient,
) (*SubmissionSnapshotResolver, error) {
	if client == nil {
		return nil, intake.ErrProblemUnavailable
	}
	return &SubmissionSnapshotResolver{client: client}, nil
}

func (resolver *SubmissionSnapshotResolver) Resolve(
	ctx context.Context,
	request intake.ProblemRequest,
) (intake.ProblemSnapshot, error) {
	if resolver == nil || resolver.client == nil || ctx == nil ||
		!validSubmissionProblemRequest(request) {
		return intake.ProblemSnapshot{}, intake.ErrProblemUnavailable
	}
	if _, err := platformtx.Client(ctx, nil); err != nil {
		return intake.ProblemSnapshot{}, err
	}

	query := ordinarySubmissionSnapshotSQL
	arguments := []any{
		request.ProblemID,
		problemcontract.StatusPublished,
		constant.ContestStatusDraftID,
		constant.ContestStatusUpcomingID,
		constant.ContestStatusRunningID,
	}
	if request.ExpectedProblemVersionID != nil {
		query = exactSubmissionSnapshotSQL
		arguments = []any{
			request.ProblemID,
			*request.ExpectedProblemVersionID,
			*request.ExpectedTestsetRevisionID,
		}
	}
	rows, err := resolver.client.DB(ctx).Problem.QueryContext(
		ctx,
		query,
		arguments...,
	)
	if err != nil {
		return intake.ProblemSnapshot{}, fmt.Errorf(
			"lock submission problem snapshot: %w",
			err,
		)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return intake.ProblemSnapshot{}, fmt.Errorf(
				"lock submission problem snapshot: %w",
				err,
			)
		}
		return intake.ProblemSnapshot{}, intake.ErrProblemUnavailable
	}

	var (
		snapshotJSON []byte
		result       intake.ProblemSnapshot
	)
	if err := rows.Scan(&snapshotJSON); err != nil {
		return intake.ProblemSnapshot{}, fmt.Errorf(
			"scan submission problem snapshot: %w",
			err,
		)
	}
	if rows.Next() {
		return intake.ProblemSnapshot{}, intake.ErrProblemUnavailable
	}
	if err := rows.Err(); err != nil {
		return intake.ProblemSnapshot{}, fmt.Errorf(
			"read submission problem snapshot: %w",
			err,
		)
	}
	var snapshot problementity.ProblemVersion
	if json.Unmarshal(snapshotJSON, &snapshot) != nil {
		return intake.ProblemSnapshot{}, intake.ErrProblemUnavailable
	}
	snapshot.Reward.Checksum = snapshot.RewardChecksum
	if snapshot.Validate() != nil {
		return intake.ProblemSnapshot{}, intake.ErrProblemUnavailable
	}
	result.ProblemID = snapshot.ProblemID
	result.ProblemVersionID = snapshot.ID
	result.TestsetRevisionID = snapshot.TestsetRevisionID
	result.TestPackageSHA256 = snapshot.TestPackageChecksum
	result.TestCount = snapshot.TestCount
	result.CheckerKey = snapshot.CheckerKey
	result.CheckerVersion = snapshot.CheckerVersion
	result.CheckerConfig = append(json.RawMessage(nil), snapshot.CheckerConfig...)
	result.AllowedRuntimeKeys = append([]string(nil), snapshot.AllowedRuntimeKeys...)
	result.RewardSnapshot, _ = json.Marshal(snapshot.Reward)
	result.RewardSnapshotChecksum = snapshot.RewardChecksum
	result.CPUTimeMilliseconds = snapshot.Limits.CPUTimeMilliseconds
	result.WallTimeMilliseconds = snapshot.Limits.WallTimeMilliseconds
	result.MemoryKilobytes = snapshot.Limits.MemoryKilobytes
	result.OutputBytes = snapshot.Limits.OutputBytes
	result.ProcessCount = snapshot.Limits.ProcessCount
	if !validSubmissionProblemSnapshot(request, result) {
		return intake.ProblemSnapshot{}, intake.ErrProblemUnavailable
	}
	return result, nil
}

const ordinarySubmissionSnapshotSQL = `
SELECT version.snapshot
FROM problems AS current_problem
JOIN problem_versions AS version
  ON version.problem_id = current_problem.id
 AND version.version = current_problem.version
WHERE current_problem.id = $1
  AND current_problem.status_id = $2
  AND NOT EXISTS (
    SELECT 1
    FROM contest_problems AS selection
    JOIN contests AS contest ON contest.id = selection.contest_id
    WHERE selection.problem_id = current_problem.id
      AND contest.deleted_at IS NULL
      AND (
        contest.status_id = $3
        OR (contest.status_id IN ($4, $5) AND contest.end_time > clock_timestamp())
      )
  )
FOR SHARE OF current_problem`

const exactSubmissionSnapshotSQL = `
SELECT selected.problem_snapshot
FROM contest_problems AS selected
WHERE selected.problem_id = $1
  AND selected.problem_version_id = $2
  AND selected.testset_revision_id = $3
  AND selected.snapshot_checksum IS NOT NULL
ORDER BY selected.created_at, selected.id
LIMIT 1`

func validSubmissionProblemRequest(request intake.ProblemRequest) bool {
	if request.ProblemID == uuid.Nil ||
		strings.TrimSpace(request.RuntimeKey) == "" ||
		(request.ExpectedProblemVersionID == nil) !=
			(request.ExpectedTestsetRevisionID == nil) {
		return false
	}
	if request.ExpectedProblemVersionID == nil {
		return request.ExpectedCheckerKey == "" &&
			request.ExpectedCheckerVersion == "" &&
			len(request.ExpectedCheckerConfig) == 0 &&
			len(request.ExpectedAllowedRuntimeKeys) == 0 &&
			request.ExpectedSnapshotChecksum == nil
	}
	return *request.ExpectedProblemVersionID != uuid.Nil &&
		*request.ExpectedTestsetRevisionID != uuid.Nil &&
		request.ExpectedCheckerKey != "" &&
		request.ExpectedCheckerVersion != "" &&
		jsonObject(request.ExpectedCheckerConfig) &&
		validRuntimeSet(request.ExpectedAllowedRuntimeKeys) &&
		request.ExpectedSnapshotChecksum != nil &&
		*request.ExpectedSnapshotChecksum != ([32]byte{})
}

func validSubmissionProblemSnapshot(
	request intake.ProblemRequest,
	result intake.ProblemSnapshot,
) bool {
	if result.ProblemID != request.ProblemID ||
		result.ProblemVersionID == uuid.Nil ||
		result.TestsetRevisionID == uuid.Nil ||
		result.TestPackageSHA256 == ([32]byte{}) ||
		result.CheckerKey == "" ||
		result.CheckerVersion == "" ||
		!jsonObject(result.CheckerConfig) ||
		!validRewardSnapshot(result.RewardSnapshot, result.RewardSnapshotChecksum) ||
		!validRuntimeSet(result.AllowedRuntimeKeys) ||
		!containsRuntime(result.AllowedRuntimeKeys, request.RuntimeKey) ||
		result.CPUTimeMilliseconds < 1 ||
		result.WallTimeMilliseconds < result.CPUTimeMilliseconds ||
		result.MemoryKilobytes < 1 ||
		result.OutputBytes < 1 ||
		result.ProcessCount < 1 ||
		result.TestCount < 1 {
		return false
	}
	if request.ExpectedProblemVersionID == nil {
		return true
	}
	return result.ProblemVersionID == *request.ExpectedProblemVersionID &&
		result.TestsetRevisionID == *request.ExpectedTestsetRevisionID &&
		result.CheckerKey == request.ExpectedCheckerKey &&
		result.CheckerVersion == request.ExpectedCheckerVersion &&
		jsonDocumentsEqual(result.CheckerConfig, request.ExpectedCheckerConfig) &&
		slices.Equal(
			result.AllowedRuntimeKeys,
			request.ExpectedAllowedRuntimeKeys,
		) &&
		result.RewardSnapshotChecksum == *request.ExpectedSnapshotChecksum
}

func validRewardSnapshot(value json.RawMessage, checksum [32]byte) bool {
	document := struct {
		DifficultyID          uuid.UUID                      `json:"difficulty_id"`
		DifficultyVersion     int64                          `json:"difficulty_version"`
		DifficultyName        string                         `json:"difficulty_name"`
		DifficultyLevel       int                            `json:"difficulty_level"`
		DifficultyDescription string                         `json:"difficulty_description"`
		BaseExperience        int64                          `json:"base_exp"`
		Tags                  problementity.TagSnapshot      `json:"tags"`
		Elements              *problementity.ElementSnapshot `json:"elements"`
	}{}
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&document) != nil {
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return false
	}
	return (problementity.RewardSnapshot{
		DifficultyID:          document.DifficultyID,
		DifficultyVersion:     document.DifficultyVersion,
		DifficultyName:        document.DifficultyName,
		DifficultyLevel:       document.DifficultyLevel,
		DifficultyDescription: document.DifficultyDescription,
		BaseExperience:        document.BaseExperience,
		Tags:                  document.Tags,
		Elements:              document.Elements,
		Checksum:              checksum,
	}).Validate() == nil
}

func validRuntimeSet(values []string) bool {
	if len(values) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value == "" || value != strings.TrimSpace(value) {
			return false
		}
		if _, duplicate := seen[value]; duplicate {
			return false
		}
		seen[value] = struct{}{}
	}
	return true
}

func containsRuntime(values []string, want string) bool {
	return slices.Contains(values, want)
}

func jsonObject(value json.RawMessage) bool {
	var document any
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	if decoder.Decode(&document) != nil {
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return false
	}
	_, object := document.(map[string]any)
	return object
}

func jsonDocumentsEqual(left, right json.RawMessage) bool {
	decode := func(value json.RawMessage) (any, error) {
		var document any
		decoder := json.NewDecoder(bytes.NewReader(value))
		decoder.UseNumber()
		if err := decoder.Decode(&document); err != nil {
			return nil, err
		}
		if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			return nil, errors.New("invalid trailing JSON data")
		}
		return document, nil
	}
	leftDocument, leftErr := decode(left)
	rightDocument, rightErr := decode(right)
	return leftErr == nil &&
		rightErr == nil &&
		reflect.DeepEqual(leftDocument, rightDocument)
}

var _ intake.ProblemResolver = (*SubmissionSnapshotResolver)(nil)
