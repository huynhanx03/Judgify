package db

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/constant"
	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
)

var ErrInvalidLifecycleRepository = errors.New("contest lifecycle repository: invalid dependency or command")

type LifecycleRepository struct{ client *dbent.EntClient }

func NewLifecycleRepository(client *dbent.EntClient) (*LifecycleRepository, error) {
	if client == nil {
		return nil, ErrInvalidLifecycleRepository
	}
	return &LifecycleRepository{client: client}, nil
}

var _ ports.LifecycleRepository = (*LifecycleRepository)(nil)

type lockedLifecycleContest struct {
	id                         uuid.UUID
	state                      entity.ContestState
	version                    int64
	startTime                  time.Time
	endTime                    time.Time
	registrationMode           entity.RegistrationMode
	registrationOpensAt        sql.NullTime
	registrationClosesAt       sql.NullTime
	maxParticipants            sql.NullInt64
	nextSequence               int64
	scoringPolicy              entity.ScoringPolicy
	scoringPolicyVersion       int64
	standingsProjectionVersion int64
	rated                      bool
	ratingAlgorithmVersion     string
}

func (repository *LifecycleRepository) Transition(
	ctx context.Context,
	command ports.TransitionCommand,
) (ports.TransitionResult, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		command.ContestID == uuid.Nil || command.IdempotencyKey == uuid.Nil ||
		(!command.System && command.ActorUserID == uuid.Nil) ||
		(command.System && (command.ActorUserID != uuid.Nil || command.ActorSessionID != nil)) ||
		command.ExpectedVersion < 1 ||
		!command.Target.Valid() || command.CommandHash == ([32]byte{}) {
		return ports.TransitionResult{}, ErrInvalidLifecycleRepository
	}
	if _, err := platformtx.Client(ctx, nil); err != nil {
		return ports.TransitionResult{}, errors.Join(ErrInvalidLifecycleRepository, err)
	}
	client := repository.client.DB(ctx)
	contest, err := lockLifecycleContest(ctx, client, command.ContestID)
	if err != nil {
		return ports.TransitionResult{}, err
	}
	if replay, found, err := lifecycleReplay(ctx, client, command); err != nil {
		return ports.TransitionResult{}, err
	} else if found {
		return replay, nil
	}
	if contest.version != command.ExpectedVersion {
		return ports.TransitionResult{}, entity.ErrContestVersionConflict
	}
	if err := entity.ValidateContestTransition(contest.state, command.Target); err != nil &&
		(!command.System || contest.state != entity.ContestUpcoming || command.Target != entity.ContestEnded) {
		return ports.TransitionResult{}, err
	}
	now, err := lifecycleDatabaseClock(ctx, client)
	if err != nil {
		return ports.TransitionResult{}, err
	}
	if err := validateLockedLifecycleTransition(ctx, client, contest, command.Target, now, command.System); err != nil {
		return ports.TransitionResult{}, err
	}
	nextVersion := contest.version + 1
	result, err := client.Contest.ExecContext(ctx, `
UPDATE contests
SET status_id = $3::bigint, version = $4, updated_at = $5,
    published_at = CASE WHEN $3::bigint = $7::bigint THEN $5 ELSE published_at END,
    started_at = CASE WHEN $3::bigint = $8::bigint THEN $5 ELSE started_at END,
    ended_at = CASE WHEN $3::bigint = $9::bigint THEN $5 ELSE ended_at END,
    cancelled_at = CASE WHEN $3::bigint = $10::bigint THEN $5 ELSE cancelled_at END
WHERE id = $1 AND version = $2 AND status_id = $6::bigint AND deleted_at IS NULL`,
		command.ContestID, command.ExpectedVersion, contestStateID(command.Target), nextVersion, now,
		contestStateID(contest.state), constant.ContestStatusUpcomingID, constant.ContestStatusRunningID,
		constant.ContestStatusEndedID, constant.ContestStatusCancelledID,
	)
	if err != nil {
		return ports.TransitionResult{}, fmt.Errorf("update contest lifecycle: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil || updated != 1 {
		return ports.TransitionResult{}, entity.ErrContestVersionConflict
	}
	transition := ports.TransitionResult{
		ContestID: command.ContestID, From: contest.state, To: command.Target,
		Version: nextVersion, OccurredAt: now, CommandID: command.IdempotencyKey,
	}
	if err := storeContestCommandReceipt(
		ctx, client, contestLifecycleReceiptType, contestLifecycleScopeType,
		command.ContestID.String(), command.IdempotencyKey, command.CommandHash, transition,
	); err != nil {
		return ports.TransitionResult{}, err
	}
	return transition, nil
}

func lockLifecycleContest(ctx context.Context, client *generate.Client, contestID uuid.UUID) (lockedLifecycleContest, error) {
	rows, err := client.Contest.QueryContext(ctx, `
SELECT id, status_id, version, start_time, end_time, registration_mode,
       registration_opens_at, registration_closes_at, max_participants,
       next_submission_sequence, scoring_policy, scoring_policy_version,
       standings_projection_version, rated, rating_algorithm_version
FROM contests
WHERE id = $1 AND deleted_at IS NULL
FOR UPDATE`, contestID)
	if err != nil {
		return lockedLifecycleContest{}, fmt.Errorf("lock contest lifecycle: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return lockedLifecycleContest{}, fmt.Errorf("lock contest lifecycle: %w", err)
		}
		return lockedLifecycleContest{}, entity.ErrContestNotFound
	}
	var result lockedLifecycleContest
	var stateID int
	var mode, policy string
	if err := rows.Scan(
		&result.id, &stateID, &result.version, &result.startTime, &result.endTime,
		&mode, &result.registrationOpensAt, &result.registrationClosesAt,
		&result.maxParticipants, &result.nextSequence, &policy,
		&result.scoringPolicyVersion,
		&result.standingsProjectionVersion,
		&result.rated,
		&result.ratingAlgorithmVersion,
	); err != nil {
		return lockedLifecycleContest{}, fmt.Errorf("scan contest lifecycle: %w", err)
	}
	if rows.Next() {
		return lockedLifecycleContest{}, ErrInvalidLifecycleRepository
	}
	result.state = contestStateFromID(stateID)
	result.registrationMode = entity.RegistrationMode(mode)
	result.scoringPolicy = entity.ScoringPolicy(policy)
	return result, rows.Err()
}

func lifecycleReplay(
	ctx context.Context,
	client *generate.Client,
	command ports.TransitionCommand,
) (ports.TransitionResult, bool, error) {
	payload, found, err := loadContestCommandReceipt(
		ctx, client, contestLifecycleReceiptType, contestLifecycleScopeType,
		command.ContestID.String(), command.IdempotencyKey, command.CommandHash,
	)
	if err != nil {
		return ports.TransitionResult{}, false, err
	}
	if !found {
		return ports.TransitionResult{}, false, nil
	}
	result, err := decodeContestCommandReceipt[ports.TransitionResult](payload)
	if err != nil || result.ContestID != command.ContestID || result.CommandID != command.IdempotencyKey ||
		result.Version < 2 || result.OccurredAt.IsZero() || !result.From.Valid() || !result.To.Valid() {
		return ports.TransitionResult{}, false, ErrInvalidLifecycleRepository
	}
	result.ExactReplay = true
	return result, true, nil
}

func lifecycleDatabaseClock(ctx context.Context, client *generate.Client) (time.Time, error) {
	rows, err := client.Contest.QueryContext(ctx, `SELECT clock_timestamp()`)
	if err != nil {
		return time.Time{}, fmt.Errorf("read contest database clock: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return time.Time{}, ErrInvalidLifecycleRepository
	}
	var now time.Time
	if err := rows.Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("scan contest database clock: %w", err)
	}
	return now.UTC(), rows.Err()
}

func validateLockedLifecycleTransition(
	ctx context.Context,
	client *generate.Client,
	contest lockedLifecycleContest,
	target entity.ContestState,
	now time.Time,
	system bool,
) error {
	if target == entity.ContestUpcoming || target == entity.ContestRunning {
		if !contest.startTime.Before(contest.endTime) || !contest.registrationMode.Valid() ||
			!contest.scoringPolicy.Valid() || contest.scoringPolicyVersion < 1 ||
			contest.standingsProjectionVersion < 1 ||
			contest.ratingAlgorithmVersion !=
				entity.RatingAlgorithmExpectedScoreV2 ||
			contest.nextSequence < 1 || (contest.maxParticipants.Valid && contest.maxParticipants.Int64 < 1) {
			return entity.ErrContestPolicy
		}
		if contest.registrationMode == entity.RegistrationModeRegistered {
			if !contest.registrationOpensAt.Valid || !contest.registrationClosesAt.Valid ||
				contest.registrationOpensAt.Time.After(contest.registrationClosesAt.Time) ||
				contest.registrationClosesAt.Time.After(contest.startTime) {
				return entity.ErrContestPolicy
			}
		} else if contest.registrationOpensAt.Valid || contest.registrationClosesAt.Valid {
			return entity.ErrContestPolicy
		}
	}
	switch target {
	case entity.ContestUpcoming:
		if !now.Before(contest.startTime) {
			return entity.ErrContestTransition
		}
		count, err := countContestProblemSnapshots(ctx, client, contest.id)
		if err != nil {
			return err
		}
		if count == 0 {
			count, err = freezeContestProblemSnapshots(ctx, client, contest.id, now)
			if err != nil {
				return err
			}
		}
		if count < 1 {
			return entity.ErrContestProblemSnapshot
		}
	case entity.ContestRunning:
		if now.Before(contest.startTime) || !now.Before(contest.endTime) {
			return entity.ErrContestTransition
		}
	case entity.ContestEnded:
		// A human operator may emergency-end early. A system transition may
		// also reconcile an expired upcoming contest directly to ended, but
		// database time must show that its window has elapsed.
		if system && now.Before(contest.endTime) {
			return entity.ErrContestTransition
		}
	case entity.ContestCancelled:
	default:
		return entity.ErrContestTransition
	}
	return nil
}

func countContestProblemSnapshots(ctx context.Context, client *generate.Client, contestID uuid.UUID) (int64, error) {
	rows, err := client.Contest.QueryContext(ctx, `SELECT COUNT(*) FROM contest_problems WHERE contest_id = $1 AND snapshot_checksum IS NOT NULL`, contestID)
	if err != nil {
		return 0, fmt.Errorf("count contest problem snapshots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return 0, ErrInvalidLifecycleRepository
	}
	var count int64
	if err := rows.Scan(&count); err != nil {
		return 0, fmt.Errorf("scan contest problem snapshot count: %w", err)
	}
	return count, rows.Err()
}

type selectedContestProblem struct {
	id                 uuid.UUID
	displayOrder       int
	alias              string
	points             sql.NullInt64
	visibleBeforeStart bool
	problemID          uuid.UUID
	problemVersionID   uuid.UUID
	testsetRevisionID  uuid.UUID
	checkerKey         string
	checkerVersion     string
	checkerConfig      json.RawMessage
	allowedRuntimeKeys json.RawMessage
	contentChecksum    []byte
	problemSnapshot    json.RawMessage
}

func freezeContestProblemSnapshots(
	ctx context.Context,
	client *generate.Client,
	contestID uuid.UUID,
	now time.Time,
) (int64, error) {
	countRows, err := client.Contest.QueryContext(ctx, `
SELECT COUNT(*)
FROM contest_problems
WHERE contest_id = $1 AND problem_version_id IS NULL`,
		contestID,
	)
	if err != nil {
		return 0, fmt.Errorf("count contest draft problem selection: %w", err)
	}
	if !countRows.Next() {
		return 0, errors.Join(entity.ErrContestProblemSnapshot, countRows.Close())
	}
	var selectedCount int
	if err := countRows.Scan(&selectedCount); err != nil {
		return 0, errors.Join(fmt.Errorf(
			"scan contest draft problem selection count: %w",
			err,
		), countRows.Close())
	}
	if countRows.Next() {
		return 0, errors.Join(entity.ErrContestProblemSnapshot, countRows.Close())
	}
	if err := countRows.Err(); err != nil {
		return 0, errors.Join(fmt.Errorf(
			"read contest draft problem selection count: %w",
			err,
		), countRows.Close())
	}
	if err := countRows.Close(); err != nil {
		return 0, fmt.Errorf(
			"close contest draft problem selection count: %w",
			err,
		)
	}
	if selectedCount < 1 ||
		selectedCount > maximumContestProblemProjections {
		return 0, entity.ErrContestProblemSnapshot
	}

	rows, err := client.Contest.QueryContext(ctx, `
SELECT selected.id, selected.display_order, selected.alias, selected.points,
       selected.visible_before_start,
       current_problem.id, current_version.id, current_version.snapshot
FROM contest_problems AS selected
JOIN problems AS current_problem ON current_problem.id = selected.problem_id
JOIN problem_versions AS current_version
  ON current_version.problem_id = current_problem.id
 AND current_version.version = current_problem.version
WHERE selected.contest_id = $1
  AND selected.problem_version_id IS NULL
  AND current_problem.status_id = $3
ORDER BY selected.display_order, selected.id
LIMIT $2
FOR UPDATE OF selected, current_problem`,
		contestID,
		maximumContestProblemProjections+1,
		problemcontract.StatusPublished,
	)
	if err != nil {
		return 0, fmt.Errorf("lock contest draft problem selection: %w", err)
	}
	var selected []selectedContestProblem
	for rows.Next() {
		var problem selectedContestProblem
		if err := rows.Scan(
			&problem.id, &problem.displayOrder, &problem.alias, &problem.points,
			&problem.visibleBeforeStart,
			&problem.problemID, &problem.problemVersionID,
			&problem.problemSnapshot,
		); err != nil {
			return 0, errors.Join(fmt.Errorf("scan contest draft problem selection: %w", err), rows.Close())
		}
		var snapshot problementity.ProblemVersion
		if err := json.Unmarshal(problem.problemSnapshot, &snapshot); err != nil {
			return 0, errors.Join(entity.ErrContestProblemSnapshot, rows.Close())
		}
		if snapshot.ID != problem.problemVersionID {
			return 0, errors.Join(entity.ErrContestProblemSnapshot, rows.Close())
		}
		problem.testsetRevisionID = snapshot.TestsetRevisionID
		problem.checkerKey = snapshot.CheckerKey
		problem.checkerVersion = snapshot.CheckerVersion
		problem.checkerConfig = append(problem.checkerConfig[:0], snapshot.CheckerConfig...)
		problem.allowedRuntimeKeys, _ = json.Marshal(snapshot.AllowedRuntimeKeys)
		problem.contentChecksum = append(problem.contentChecksum[:0], snapshot.ContentChecksum[:]...)
		selected = append(selected, problem)
		if len(selected) > maximumContestProblemProjections {
			return 0, errors.Join(entity.ErrContestProblemSnapshot, rows.Close())
		}
	}
	if err := rows.Err(); err != nil {
		return 0, errors.Join(fmt.Errorf("read contest draft problem selection: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close contest draft problem selection: %w", err)
	}
	if len(selected) != selectedCount {
		return 0, entity.ErrContestProblemSnapshot
	}

	for index, problem := range selected {
		if !validSelectedContestProblem(problem) ||
			problem.id == uuid.Nil ||
			problem.displayOrder != index+1 {
			return 0, entity.ErrContestProblemSnapshot
		}
		checksum := sha256.New()
		writeContestProblemChecksumPart(
			checksum,
			[]byte("judgify.contest-problem-snapshot.v3"),
		)
		writeContestProblemChecksumPart(checksum, contestID[:])
		writeContestProblemChecksumPart(checksum, problem.problemID[:])
		writeContestProblemChecksumPart(
			checksum,
			problem.problemVersionID[:],
		)
		writeContestProblemChecksumPart(
			checksum,
			problem.testsetRevisionID[:],
		)
		writeContestProblemChecksumPart(checksum, problem.contentChecksum)
		writeContestProblemChecksumPart(checksum, problem.problemSnapshot)
		writeContestProblemChecksumPart(
			checksum,
			[]byte(problem.checkerKey),
		)
		writeContestProblemChecksumPart(
			checksum,
			[]byte(problem.checkerVersion),
		)
		writeContestProblemChecksumPart(checksum, problem.checkerConfig)
		writeContestProblemChecksumPart(
			checksum,
			problem.allowedRuntimeKeys,
		)
		var displayOrder [8]byte
		binary.BigEndian.PutUint64(
			displayOrder[:],
			uint64(problem.displayOrder),
		)
		writeContestProblemChecksumPart(
			checksum,
			displayOrder[:],
		)
		writeContestProblemChecksumPart(
			checksum,
			[]byte(problem.alias),
		)
		var encodedPoints []byte
		var storedPoints any
		if problem.points.Valid {
			encodedPoints = make([]byte, 8)
			binary.BigEndian.PutUint64(
				encodedPoints,
				uint64(problem.points.Int64),
			)
			storedPoints = problem.points.Int64
		}
		writeContestProblemChecksumPart(checksum, encodedPoints)
		writeContestProblemChecksumPart(checksum, []byte(`{}`))
		visibleBeforeStart := byte(0)
		if problem.visibleBeforeStart {
			visibleBeforeStart = 1
		}
		writeContestProblemChecksumPart(
			checksum,
			[]byte{visibleBeforeStart},
		)
		result, err := client.Contest.ExecContext(ctx, `
UPDATE contest_problems
SET problem_version_id = $1,
    testset_revision_id = $2,
    problem_snapshot = $3,
    points = $4,
    penalty_policy = '{}'::jsonb,
    checker_key = $5,
    checker_version = $6,
    checker_config = $7,
    allowed_runtime_keys = $8,
    snapshot_checksum = $9,
    updated_at = $10
WHERE id = $11 AND contest_id = $12 AND problem_version_id IS NULL`,
			problem.problemVersionID, problem.testsetRevisionID,
			problem.problemSnapshot, storedPoints,
			problem.checkerKey, problem.checkerVersion, problem.checkerConfig,
			problem.allowedRuntimeKeys, checksum.Sum(nil), now, problem.id, contestID,
		)
		if err != nil {
			return 0, fmt.Errorf("freeze contest problem snapshot: %w", err)
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("count frozen contest problem snapshot: %w", err)
		}
		if updated != 1 {
			return 0, entity.ErrContestProblemSnapshot
		}
	}
	return int64(len(selected)), nil
}

func validSelectedContestProblem(problem selectedContestProblem) bool {
	if problem.displayOrder < 1 ||
		!contestProblemAliasPattern.MatchString(problem.alias) ||
		(problem.points.Valid && problem.points.Int64 < 1) ||
		problem.problemID == uuid.Nil ||
		problem.problemVersionID == uuid.Nil ||
		problem.testsetRevisionID == uuid.Nil ||
		problem.checkerKey == "" ||
		problem.checkerVersion == "" ||
		len(problem.contentChecksum) != sha256.Size {
		return false
	}
	nonzeroChecksum := false
	for _, value := range problem.contentChecksum {
		if value != 0 {
			nonzeroChecksum = true
			break
		}
	}
	var checkerConfig map[string]any
	var runtimeKeys []string
	var snapshot problementity.ProblemVersion
	if !nonzeroChecksum ||
		json.Unmarshal(problem.problemSnapshot, &snapshot) != nil ||
		snapshot.ID != problem.problemVersionID ||
		snapshot.TestsetRevisionID != problem.testsetRevisionID ||
		!bytes.Equal(snapshot.ContentChecksum[:], problem.contentChecksum) ||
		json.Unmarshal(problem.checkerConfig, &checkerConfig) != nil ||
		checkerConfig == nil ||
		json.Unmarshal(problem.allowedRuntimeKeys, &runtimeKeys) != nil ||
		len(runtimeKeys) < 1 ||
		len(runtimeKeys) > 32 {
		return false
	}
	seen := make(map[string]struct{}, len(runtimeKeys))
	for _, runtimeKey := range runtimeKeys {
		if !contestRuntimeKeyPattern.MatchString(runtimeKey) {
			return false
		}
		if _, exists := seen[runtimeKey]; exists {
			return false
		}
		seen[runtimeKey] = struct{}{}
	}
	return true
}

func writeContestProblemChecksumPart(
	checksum hash.Hash,
	value []byte,
) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = checksum.Write(length[:])
	_, _ = checksum.Write(value)
}
