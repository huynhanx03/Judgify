package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	entsql "entgo.io/ent/dialect/sql"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/status"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const (
	claimAdvisoryLock    int64 = 0x4a554447494659
	leaseTokenBytes            = 32
	maximumClaimBatch          = 64
	maximumReapBatch           = 256
	maximumLeaseDuration       = 24 * time.Hour
)

var ErrInvalidJobRepository = errors.New("submission jobs: invalid repository operation")

type jobSQLDatabase interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
}

type JobRepositoryConfig struct {
	HeartbeatFreshness time.Duration
	LaneWeights        map[string]int
}

type JobRepository struct {
	db        jobSQLDatabase
	random    io.Reader
	newID     func() uuid.UUID
	freshness time.Duration

	laneMu      sync.Mutex
	laneCredit  [3]int
	laneWeights [3]int
}

func NewJobRepository(database jobSQLDatabase, config JobRepositoryConfig) (*JobRepository, error) {
	if database == nil || config.HeartbeatFreshness <= 0 {
		return nil, ErrInvalidJobRepository
	}
	weights := [3]int{60, 35, 5}
	knownLanes := map[string]struct{}{
		"contest": {}, "regular": {}, "maintenance": {},
	}
	for index, lane := range [...]string{"contest", "regular", "maintenance"} {
		if value, ok := config.LaneWeights[lane]; ok {
			if value <= 0 {
				return nil, ErrInvalidJobRepository
			}
			weights[index] = value
		}
	}
	for lane := range config.LaneWeights {
		if _, known := knownLanes[lane]; !known {
			return nil, ErrInvalidJobRepository
		}
	}
	totalWeight := 0
	for _, weight := range weights {
		if weight > int(^uint(0)>>1)-totalWeight {
			return nil, ErrInvalidJobRepository
		}
		totalWeight += weight
	}
	return &JobRepository{
		db: database, random: rand.Reader, newID: uuid.New,
		freshness: config.HeartbeatFreshness, laneWeights: weights,
	}, nil
}

// NewJobRepositoryFromEnt borrows the process SQL pool. The repository never
// closes the pool and never performs schema changes.
func NewJobRepositoryFromEnt(client *dbent.EntClient, config JobRepositoryConfig) (*JobRepository, error) {
	if client == nil {
		return nil, ErrInvalidJobRepository
	}
	driver, ok := client.DialectDriver()
	if !ok {
		return nil, ErrInvalidJobRepository
	}
	sqlDriver, ok := driver.(*entsql.Driver)
	if !ok || sqlDriver.DB() == nil {
		return nil, ErrInvalidJobRepository
	}
	return NewJobRepository(sqlDriver.DB(), config)
}

type claimCandidate struct {
	tenantID          uuid.UUID
	submissionID      uuid.UUID
	runID             uuid.UUID
	runNumber         int64
	lane              string
	basePriority      int
	jobCreatedAt      time.Time
	attempts          uint32
	maxAttempts       uint32
	originCID         string
	originTraceparent sql.NullString
	submissionVersion int64
	spec              ports.RunExecutionSnapshot
}

// Claim locks the exact worker boot, serializes configured running bounds,
// matches one complete normalized capability tuple, and commits the job,
// attempt, and queued-to-claimed transition together.
func (repository *JobRepository) Claim(
	ctx context.Context,
	request ports.RunClaimRequest,
) ([]ports.RunLease, error) {
	if repository == nil || repository.db == nil || ctx == nil ||
		request.WorkerID == uuid.Nil || request.WorkerBootID == uuid.Nil ||
		request.LeaseOwner == "" || len(request.LeaseOwner) > 128 ||
		request.LeaseDuration <= 0 || request.LeaseDuration > maximumLeaseDuration ||
		request.Capacity <= 0 || request.GlobalRunningLimit <= 0 ||
		request.PerUserRunningLimit <= 0 {
		return nil, ErrInvalidJobRepository
	}
	freshness := repository.freshness
	if request.HeartbeatFreshness > 0 && request.HeartbeatFreshness < freshness {
		freshness = request.HeartbeatFreshness
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("begin job claim: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return nil, err
	}

	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := takeClaimAdvisoryLock(ctx, tx); err != nil {
		return nil, err
	}
	var claimsEnabled bool
	var heartbeatAt time.Time
	var freeCapacity int
	err = tx.QueryRowContext(ctx, `
		SELECT worker.claims_enabled, worker.heartbeat_at, worker.free_capacity
		FROM judge_worker_instances AS worker
		WHERE worker.id = $1 AND worker.boot_id = $2
			AND NOT EXISTS (
				SELECT 1
				FROM judge_worker_instances AS newer
				WHERE newer.worker_key = worker.worker_key
					AND (
						newer.boot_started_at > worker.boot_started_at
						OR (
							newer.boot_started_at = worker.boot_started_at
							AND newer.id > worker.id
						)
					)
			)
		FOR UPDATE OF worker`, request.WorkerID, request.WorkerBootID,
	).Scan(&claimsEnabled, &heartbeatAt, &freeCapacity)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ports.ErrClaimDenied
	}
	if err != nil {
		return nil, fmt.Errorf("lock worker claim boot: %w", err)
	}
	if !claimsEnabled || heartbeatAt.After(now) ||
		now.Sub(heartbeatAt) > freshness || freeCapacity <= 0 {
		return nil, ports.ErrClaimDenied
	}
	capacity := minInt(request.Capacity, freeCapacity, maximumClaimBatch)
	leases := make([]ports.RunLease, 0, capacity)
	committed := false
	defer func() {
		if !committed {
			wipeRepositoryLeaseTokens(leases)
		}
	}()
	for len(leases) < capacity {
		candidate, found, claimErr := repository.nextCompatibleCandidate(ctx, tx, request, now)
		if claimErr != nil {
			return nil, claimErr
		}
		if !found {
			break
		}
		lease, leaseErr := repository.leaseCandidate(ctx, tx, request, now, candidate)
		if leaseErr != nil {
			return nil, leaseErr
		}
		leases = append(leases, lease)
	}
	if len(leases) != 0 {
		result, updateErr := tx.ExecContext(ctx, `
			UPDATE judge_worker_instances
			SET free_capacity = free_capacity - $3, updated_at = $4
			WHERE id = $1 AND boot_id = $2 AND free_capacity >= $3`,
			request.WorkerID, request.WorkerBootID, len(leases), now,
		)
		if updateErr != nil {
			return nil, fmt.Errorf("reserve worker capacity: %w", updateErr)
		}
		if affected, affectErr := result.RowsAffected(); affectErr != nil || affected != 1 {
			return nil, ports.ErrClaimDenied
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit job claim: %w", err)
	}
	committed = true
	return leases, nil
}

func (repository *JobRepository) DispatchStatus(
	ctx context.Context,
	runID uuid.UUID,
) (entity.DispatchState, time.Time, error) {
	if repository == nil || repository.db == nil || ctx == nil || runID == uuid.Nil {
		return "", time.Time{}, ErrInvalidJobRepository
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("begin judge dispatch status read: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return "", time.Time{}, err
	}
	var state entity.DispatchState
	var availableAt time.Time
	if err := tx.QueryRowContext(ctx, `
		SELECT CASE
				WHEN run.status_id = $2 THEN 'cancelled'
				WHEN run.status_id = $3 AND run.attempt_count >= run.max_attempts THEN 'dead'
				WHEN run.status_id BETWEEN $4 AND $5 THEN 'done'
				WHEN run.status_id = $6 THEN 'leased'
				WHEN run.retry_at > clock_timestamp() THEN 'retry_wait'
				ELSE 'ready'
			END,
			COALESCE(run.lease_until, run.retry_at, run.created_at)
		FROM submission_run_execution AS spec
		JOIN submissions AS submission ON submission.id = spec.submission_id
		JOIN submission_runs AS run
			ON run.submission_id = spec.submission_id AND run.run_number = spec.run_number
		WHERE spec.id = $1`, runID,
		status.SubmissionCancelled, status.SubmissionSystemError,
		status.SubmissionAccepted, status.SubmissionOutputLimitExceeded,
		status.SubmissionJudging,
	).Scan(&state, &availableAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", time.Time{}, ports.ErrClaimDenied
		}
		return "", time.Time{}, fmt.Errorf("read judge dispatch status: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", time.Time{}, fmt.Errorf("commit judge dispatch status read: %w", err)
	}
	return state, availableAt, nil
}

func (repository *JobRepository) nextCompatibleCandidate(
	ctx context.Context,
	tx *sql.Tx,
	request ports.RunClaimRequest,
	now time.Time,
) (claimCandidate, bool, error) {
	preferred := repository.nextLane()
	for offset := 0; offset < 3; offset++ {
		lane := [...]string{"contest", "regular", "maintenance"}[(preferred+offset)%3]
		candidate, found, err := queryClaimCandidate(ctx, tx, request, now, lane)
		if err != nil {
			return claimCandidate{}, false, err
		}
		if found {
			return candidate, true, nil
		}
	}
	return claimCandidate{}, false, nil
}

func (repository *JobRepository) nextLane() int {
	repository.laneMu.Lock()
	defer repository.laneMu.Unlock()
	total := 0
	selected := 0
	for index, weight := range repository.laneWeights {
		repository.laneCredit[index] += weight
		total += weight
		if repository.laneCredit[index] > repository.laneCredit[selected] {
			selected = index
		}
	}
	repository.laneCredit[selected] -= total
	return selected
}

const exactClaimCandidateSQL = `
	SELECT
		problem.tenant_id, s.id, s.submission_id, s.run_number, run.lane,
		run.base_priority, run.created_at, run.attempt_count, run.max_attempts,
		s.origin_cid, s.origin_traceparent,
		sub.version,
		s.submission_id, s.run_number, s.user_id,
			s.problem_version_id, s.testset_revision_id, s.test_package_sha256, s.test_count, s.run_execution_protocol,
			s.runtime_key, s.runtime_profile_version, s.compiler_version,
			s.runtime_bootstrap_version, s.compile_command_id, s.run_command_id,
			s.sandbox_image_digest,
		s.artifact_manifest_version, s.artifact_manifest_checksum,
			s.supervisor_protocol_version, s.checker_key, s.checker_version,
			s.release_id, s.approved_release_manifest_checksum,
			s.checker_implementation_checksum, s.capability_profile_hash,
			s.execution_checksum, s.reward_snapshot_checksum
	FROM submission_run_execution AS s
	JOIN problems AS problem
		ON problem.id = s.problem_id
		AND problem.tenant_id = s.tenant_id
	JOIN submissions AS sub
		ON sub.id = s.submission_id
	JOIN submission_runs AS run
		ON run.submission_id = s.submission_id
		AND run.run_number = s.run_number
		AND run.status_id = $8
	WHERE run.attempt_count < run.max_attempts
		AND run.lane = $2
		AND COALESCE(run.retry_at, '-infinity'::timestamptz) <= $1
		AND EXISTS (
			SELECT 1
			FROM judge_worker_capabilities AS capability
				JOIN judge_worker_instances AS evidence_worker
					ON evidence_worker.id = capability.worker_instance_id
					AND evidence_worker.boot_id = capability.boot_id
				WHERE capability.worker_instance_id = $3
					AND capability.boot_id = $4
					AND capability.passing
					AND capability.probed_at >= evidence_worker.boot_started_at
					AND capability.probed_at <= $1
				AND capability.run_execution_protocol = s.run_execution_protocol
					AND capability.runtime_key = s.runtime_key
					AND capability.runtime_profile_version = s.runtime_profile_version
					AND capability.compiler_version = s.compiler_version
					AND capability.runtime_bootstrap_version = s.runtime_bootstrap_version
					AND capability.compile_command_id = s.compile_command_id
					AND capability.run_command_id = s.run_command_id
					AND capability.image_digest = s.sandbox_image_digest
				AND capability.manifest_version = s.artifact_manifest_version
				AND capability.manifest_checksum = s.artifact_manifest_checksum
				AND capability.supervisor_protocol = s.supervisor_protocol_version
				AND capability.checker_key = s.checker_key
				AND capability.checker_version = s.checker_version
				AND capability.checker_implementation_checksum = s.checker_implementation_checksum
				AND capability.capability_profile_hash = s.capability_profile_hash
		)
		AND EXISTS (
			SELECT 1
			FROM activated_judge_capabilities AS activation
			WHERE activation.release_id = s.release_id
				AND activation.approved_release_manifest_checksum = s.approved_release_manifest_checksum
				AND activation.state = 'active'
				AND activation.retired_at IS NULL
				AND activation.run_execution_protocol = s.run_execution_protocol
				AND activation.runtime_key = s.runtime_key
				AND activation.runtime_profile_version = s.runtime_profile_version
				AND activation.compiler_version = s.compiler_version
				AND activation.runtime_bootstrap_version = s.runtime_bootstrap_version
				AND activation.compile_command_id = s.compile_command_id
				AND activation.run_command_id = s.run_command_id
				AND activation.image_digest = s.sandbox_image_digest
				AND activation.manifest_version = s.artifact_manifest_version
				AND activation.manifest_checksum = s.artifact_manifest_checksum
				AND activation.supervisor_protocol = s.supervisor_protocol_version
				AND activation.checker_key = s.checker_key
				AND activation.checker_version = s.checker_version
				AND activation.checker_implementation_checksum = s.checker_implementation_checksum
				AND activation.capability_profile_hash = s.capability_profile_hash
		)
		AND (
			SELECT count(*)
			FROM submission_runs AS running
			WHERE running.status_id IN ($9, $10)
				AND running.lease_until > $1
		) < $5
		AND (
			SELECT count(*)
			FROM submission_runs AS user_run
			JOIN submissions AS user_submission ON user_submission.id = user_run.submission_id
			WHERE user_run.status_id IN ($9, $10)
				AND user_run.lease_until > $1
				AND user_submission.user_id = s.user_id
		) < $6
		AND ($7::uuid IS NULL OR s.id = $7)
	ORDER BY
		run.base_priority::bigint
			+ GREATEST(0, floor(extract(epoch FROM ($1 - run.created_at)) / 60))::bigint DESC,
		run.created_at ASC,
		run.id ASC
	FOR UPDATE OF sub, run SKIP LOCKED
	LIMIT 1`

func queryClaimCandidate(
	ctx context.Context,
	tx *sql.Tx,
	request ports.RunClaimRequest,
	now time.Time,
	lane string,
) (claimCandidate, bool, error) {
	var value claimCandidate
	value.spec = ports.RunExecutionSnapshot{}
	var exactJobID any
	if request.RunID != uuid.Nil {
		exactJobID = request.RunID
	}
	err := tx.QueryRowContext(
		ctx, exactClaimCandidateSQL,
		now, lane, request.WorkerID, request.WorkerBootID,
		request.GlobalRunningLimit, request.PerUserRunningLimit, exactJobID,
		status.SubmissionQueued, status.SubmissionJudging, status.SubmissionCancelled,
	).Scan(
		&value.tenantID, &value.runID, &value.submissionID,
		&value.runNumber, &value.lane,
		&value.basePriority, &value.jobCreatedAt, &value.attempts, &value.maxAttempts,
		&value.originCID, &value.originTraceparent, &value.submissionVersion,
		&value.spec.SubmissionID, &value.spec.RunNumber, &value.spec.UserID,
		&value.spec.ProblemVersionID, &value.spec.TestsetRevisionID,
		&value.spec.TestPackageSHA256,
		&value.spec.TestCount,
		&value.spec.RunExecutionProtocol, &value.spec.RuntimeKey,
		&value.spec.RuntimeProfileVersion, &value.spec.CompilerVersion,
		&value.spec.RuntimeBootstrapVersion, &value.spec.CompileCommandID,
		&value.spec.RunCommandID, &value.spec.SandboxImageDigest,
		&value.spec.ArtifactManifestVersion, &value.spec.ArtifactManifestChecksum,
		&value.spec.SupervisorProtocol, &value.spec.CheckerKey, &value.spec.CheckerVersion,
		&value.spec.ReleaseID, &value.spec.ApprovedManifestChecksum,
		&value.spec.CheckerImplementationChecksum, &value.spec.CapabilityProfileHash, &value.spec.SpecChecksum,
		&value.spec.RewardSnapshotChecksum,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return claimCandidate{}, false, nil
	}
	if err != nil {
		return claimCandidate{}, false, fmt.Errorf("select compatible judge job: %w", err)
	}
	if value.tenantID == uuid.Nil {
		return claimCandidate{}, false, fmt.Errorf("select compatible judge job: tenant ID missing")
	}
	value.spec.RunID = value.runID
	return value, true, nil
}

func (repository *JobRepository) leaseCandidate(
	ctx context.Context,
	tx *sql.Tx,
	request ports.RunClaimRequest,
	now time.Time,
	candidate claimCandidate,
) (ports.RunLease, error) {
	token := make([]byte, leaseTokenBytes)
	transferred := false
	defer func() {
		if !transferred {
			wipeBytes(token)
		}
	}()
	if _, err := io.ReadFull(repository.random, token); err != nil {
		return ports.RunLease{}, fmt.Errorf("create lease capability: %w", err)
	}
	hash := sha256.Sum256(token)
	if subtle.ConstantTimeCompare(hash[:], make([]byte, leaseTokenBytes)) == 1 {
		return ports.RunLease{}, ErrInvalidJobRepository
	}
	leaseUntil := now.Add(request.LeaseDuration)
	attemptNumber := candidate.attempts + 1
	attemptID := attemptIdentity(candidate.runID, int64(attemptNumber))
	if attemptID == uuid.Nil {
		return ports.RunLease{}, ErrInvalidJobRepository
	}
	if err := claimSubmissionRun(
		ctx, tx, candidate.submissionID, candidate.runNumber,
		int64(attemptNumber), leaseUntil, request.LeaseOwner, hash[:],
		request.WorkerID, request.WorkerBootID, now,
	); err != nil {
		return ports.RunLease{}, err
	}
	leaseHash := entity.LeaseTokenHash(hash)
	lease := ports.RunLease{
		TenantID: candidate.tenantID,
		Dispatch: entity.RunDispatch{
			SubmissionID: candidate.submissionID, RunID: candidate.runID,
			RunNumber:         candidate.runNumber,
			Lane:              candidate.lane,
			OriginCID:         candidate.originCID,
			OriginTraceparent: candidate.originTraceparent.String,
		},
		Attempt: entity.RunAttempt{
			ID: attemptID, SubmissionID: candidate.submissionID,
			RunNumber: candidate.runNumber, RunID: candidate.runID,
			AttemptNumber: attemptNumber, LeaseTokenHash: leaseHash,
			WorkerID: request.WorkerID, WorkerBootID: request.WorkerBootID,
			State: entity.AttemptCreated, StartedAt: now,
		},
		RunExecution: candidate.spec, LeaseOwner: request.LeaseOwner,
		LeaseToken: token, LeaseUntil: leaseUntil,
		SubmissionVersion: candidate.submissionVersion, BasePriority: candidate.basePriority,
		CreatedAt: candidate.jobCreatedAt,
	}
	transferred = true
	return lease, nil
}

// HeartbeatWorkerBoot advances liveness only for the current persisted boot.
// It never enables claims or rewrites capacity/evidence.
func (repository *JobRepository) HeartbeatWorkerBoot(
	ctx context.Context,
	heartbeat ports.WorkerBootHeartbeat,
) error {
	if repository == nil || repository.db == nil || ctx == nil ||
		heartbeat.WorkerID == uuid.Nil || heartbeat.WorkerBootID == uuid.Nil {
		return ErrInvalidJobRepository
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("begin worker boot heartbeat: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return err
	}
	if err := takeClaimAdvisoryLock(ctx, tx); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE judge_worker_instances AS worker
		SET heartbeat_at = $3,
			free_capacity = GREATEST(
				0,
				worker.total_capacity - (
					SELECT count(*)::integer
					FROM submission_runs AS run
					WHERE run.status_id IN ($4, $5)
						AND run.lease_until > $3
						AND run.worker_id = worker.id
						AND run.worker_boot_id = worker.boot_id
				)
			),
			updated_at = $3
		WHERE worker.id = $1 AND worker.boot_id = $2
			AND worker.boot_started_at <= $3
			AND worker.heartbeat_at <= $3
			AND NOT EXISTS (
				SELECT 1
				FROM judge_worker_instances AS newer
				WHERE newer.worker_key = worker.worker_key
					AND (
						newer.boot_started_at > worker.boot_started_at
						OR (
							newer.boot_started_at = worker.boot_started_at
							AND newer.id > worker.id
						)
					)
			)`,
		heartbeat.WorkerID, heartbeat.WorkerBootID, now,
		status.SubmissionJudging, status.SubmissionCancelled,
	)
	if err != nil {
		return fmt.Errorf("heartbeat current worker boot: %w", err)
	}
	if affected, affectErr := result.RowsAffected(); affectErr != nil || affected != 1 {
		return ports.ErrWorkerBootLost
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit worker boot heartbeat: %w", err)
	}
	return nil
}

// Heartbeat compares the fetched secret hash in constant time, then fences
// both job and attempt by owner, worker boot, current run_number, and expiry.
func (repository *JobRepository) Heartbeat(
	ctx context.Context,
	heartbeat ports.LeaseHeartbeat,
) (time.Time, error) {
	if repository == nil || repository.db == nil || ctx == nil ||
		heartbeat.RunID == uuid.Nil || heartbeat.AttemptID == uuid.Nil ||
		heartbeat.WorkerID == uuid.Nil || heartbeat.WorkerBootID == uuid.Nil ||
		heartbeat.LeaseOwner == "" || len(heartbeat.LeaseOwner) > 128 ||
		len(heartbeat.LeaseToken) != leaseTokenBytes ||
		heartbeat.ExtendTo.IsZero() {
		return time.Time{}, ErrInvalidJobRepository
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return time.Time{}, fmt.Errorf("begin job heartbeat: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return time.Time{}, err
	}
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return time.Time{}, err
	}
	if !heartbeat.ExtendTo.After(now) || heartbeat.ExtendTo.After(now.Add(maximumLeaseDuration)) {
		return time.Time{}, ErrInvalidJobRepository
	}
	var workerHeartbeat time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT worker.heartbeat_at
		FROM judge_worker_instances AS worker
		WHERE worker.id = $1 AND worker.boot_id = $2
			AND NOT EXISTS (
				SELECT 1
				FROM judge_worker_instances AS newer
				WHERE newer.worker_key = worker.worker_key
					AND (
						newer.boot_started_at > worker.boot_started_at
						OR (
							newer.boot_started_at = worker.boot_started_at
							AND newer.id > worker.id
						)
					)
			)
		`,
		heartbeat.WorkerID, heartbeat.WorkerBootID,
	).Scan(&workerHeartbeat)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ports.ErrLeaseLost
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("validate heartbeat worker boot: %w", err)
	}
	if workerHeartbeat.After(now) ||
		now.Sub(workerHeartbeat) > repository.freshness {
		return time.Time{}, ports.ErrLeaseLost
	}
	var (
		owner        string
		storedHash   []byte
		leaseUntil   time.Time
		submissionID uuid.UUID
		runNumber    int64
		statusID     int
		epoch        int64
		workerID     uuid.UUID
		workerBootID uuid.UUID
	)
	err = tx.QueryRowContext(ctx, `
		SELECT run.lease_owner, run.lease_token_hash, run.lease_until,
			run.submission_id, run.run_number, run.status_id, run.lease_epoch,
			run.worker_id, run.worker_boot_id
		FROM submission_run_execution AS spec
		JOIN submission_runs AS run
			ON run.submission_id = spec.submission_id
			AND run.run_number = spec.run_number
		WHERE spec.id = $1 AND NOT EXISTS (
			SELECT 1 FROM submission_runs AS newer
			WHERE newer.submission_id = run.submission_id
				AND newer.run_number > run.run_number
		)
		FOR UPDATE OF run`, heartbeat.RunID,
	).Scan(&owner, &storedHash, &leaseUntil, &submissionID, &runNumber, &statusID, &epoch, &workerID, &workerBootID)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ports.ErrLeaseLost
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("lock heartbeat attempt: %w", err)
	}
	presentedHash := sha256.Sum256(heartbeat.LeaseToken)
	normalizedStoredHash := make([]byte, sha256.Size)
	copy(normalizedStoredHash, storedHash)
	hashMatches := subtle.ConstantTimeEq(int32(len(storedHash)), sha256.Size) &
		subtle.ConstantTimeCompare(normalizedStoredHash, presentedHash[:])
	ownerMatches := constantTimeTextEqual(owner, heartbeat.LeaseOwner)
	if statusID != status.SubmissionJudging && statusID != status.SubmissionCancelled ||
		attemptIdentity(heartbeat.RunID, epoch) != heartbeat.AttemptID || hashMatches != 1 ||
		!ownerMatches || !leaseUntil.After(now) ||
		workerID != heartbeat.WorkerID || workerBootID != heartbeat.WorkerBootID {
		return time.Time{}, ports.ErrLeaseLost
	}
	if statusID == status.SubmissionCancelled {
		return time.Time{}, ports.ErrLeaseCancelled
	}
	err = tx.QueryRowContext(ctx, `
		UPDATE submission_runs
		SET heartbeat_at = $4, lease_until = $5, updated_at = $4
		WHERE submission_id = $1 AND run_number = $2 AND status_id = $6
			AND lease_epoch = $3 AND worker_id = $7 AND worker_boot_id = $8
			AND lease_owner = $9 AND lease_token_hash = $10 AND lease_until > $4
		RETURNING lease_until`,
		submissionID, runNumber, epoch, now, heartbeat.ExtendTo.UTC(),
		status.SubmissionJudging, heartbeat.WorkerID, heartbeat.WorkerBootID,
		heartbeat.LeaseOwner, presentedHash[:],
	).Scan(&leaseUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ports.ErrLeaseLost
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("heartbeat submission run: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return time.Time{}, fmt.Errorf("commit job heartbeat: %w", err)
	}
	return leaseUntil.UTC(), nil
}

type expiredJob struct {
	runID        uuid.UUID
	submissionID uuid.UUID
	runNumber    int64
	phase        string
	attempts     uint32
	maxAttempts  uint32
	attemptID    uuid.UUID
	workerID     uuid.UUID
	workerBootID uuid.UUID
}

func (repository *JobRepository) ReapExpired(
	ctx context.Context,
	request ports.ReapRequest,
) (ports.ReapResult, error) {
	if repository == nil || repository.db == nil || ctx == nil || request.Limit <= 0 ||
		request.Limit > maximumReapBatch || request.RetryInitial <= 0 ||
		request.RetryMaximum < request.RetryInitial ||
		request.RetryMaximum > maximumLeaseDuration {
		return ports.ReapResult{}, ErrInvalidJobRepository
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return ports.ReapResult{}, fmt.Errorf("begin expired lease reaper: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return ports.ReapResult{}, err
	}
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return ports.ReapResult{}, err
	}
	if err := takeClaimAdvisoryLock(ctx, tx); err != nil {
		return ports.ReapResult{}, err
	}
	// A retry increases the ready/retry_wait backlog observed by intake.
	// Serialize that possible increase before taking any job row lock so
	// admission cannot race an expired lease back into the bounded backlog.
	if err := takeBacklogAdmissionAdvisoryLock(ctx, tx); err != nil {
		return ports.ReapResult{}, err
	}
	result := ports.ReapResult{}
	rows, err := tx.QueryContext(ctx, `
		SELECT spec.id, run.submission_id, run.run_number,
			CASE
				WHEN run.status_id = $3 OR EXISTS (
					SELECT 1 FROM submission_runs AS newer
					WHERE newer.submission_id = run.submission_id
						AND newer.run_number > run.run_number
				) THEN 'cancelled'
				WHEN run.status_id = $4 THEN 'claimed'
				ELSE 'terminal'
			END,
			run.attempt_count, run.max_attempts,
			run.worker_id, run.worker_boot_id
		FROM submission_runs AS run
		JOIN submission_run_execution AS spec
			ON spec.submission_id = run.submission_id
			AND spec.run_number = run.run_number
		WHERE run.status_id IN ($4, $5)
			AND run.lease_until <= $1
		ORDER BY run.lease_until ASC, run.id ASC
		FOR UPDATE OF run SKIP LOCKED
		LIMIT $2`, now, request.Limit,
		status.SubmissionCancelled, status.SubmissionJudging,
		status.SubmissionCancelled)
	if err != nil {
		return ports.ReapResult{}, fmt.Errorf("select expired leases: %w", err)
	}
	values := make([]expiredJob, 0, request.Limit)
	for rows.Next() {
		var value expiredJob
		if err := rows.Scan(
			&value.runID, &value.submissionID, &value.runNumber, &value.phase,
			&value.attempts, &value.maxAttempts, &value.workerID, &value.workerBootID,
		); err != nil {
			_ = rows.Close()
			return ports.ReapResult{}, fmt.Errorf("scan expired lease: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Close(); err != nil {
		return ports.ReapResult{}, fmt.Errorf("close expired lease rows: %w", err)
	}
	for index := range values {
		values[index].attemptID = attemptIdentity(values[index].runID, int64(values[index].attempts))
	}
	for _, value := range values {
		if value.phase == string(entity.PhaseCancelled) ||
			value.phase == string(entity.PhaseTerminal) {
			if err := cancelExpiredJob(ctx, tx, value, now); err != nil {
				return ports.ReapResult{}, err
			}
			result.Cancelled++
			if err := releaseWorkerCapacity(ctx, tx, value, now); err != nil {
				return ports.ReapResult{}, err
			}
			continue
		}
		if value.attempts >= value.maxAttempts {
			if err := repository.deadExpiredJob(ctx, tx, value, now); err != nil {
				return ports.ReapResult{}, err
			}
			result.Dead++
		} else {
			delay, err := repository.fullJitterBackoff(value.attempts, request.RetryInitial, request.RetryMaximum)
			if err != nil {
				return ports.ReapResult{}, err
			}
			retryAt := now.Add(delay)
			if err := retryExpiredJob(ctx, tx, value, retryAt, now); err != nil {
				return ports.ReapResult{}, err
			}
			result.Retried++
		}
		if err := releaseWorkerCapacity(ctx, tx, value, now); err != nil {
			return ports.ReapResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ports.ReapResult{}, fmt.Errorf("commit expired lease reaper: %w", err)
	}
	return result, nil
}

// AcknowledgeCancellation closes an active lease only after the aggregate has
// been deliberately cancelled. The worker calls it after sandbox cleanup;
// keeping this separate from cancellation command handling gives the running
// process a bounded chance to stop while the lease capability remains fenced.
func (repository *JobRepository) AcknowledgeCancellation(
	ctx context.Context,
	lease ports.RunLease,
) error {
	if repository == nil || repository.db == nil || ctx == nil ||
		!validJobLeaseCapability(lease) {
		return ErrInvalidJobRepository
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("begin cancelled lease acknowledgement: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return err
	}
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return err
	}
	var (
		submissionID   uuid.UUID
		runNumber      int64
		leaseOwner     sql.NullString
		leaseTokenHash []byte
		leaseEpoch     int64
		leaseUntil     sql.NullTime
		workerID       uuid.UUID
		workerBootID   uuid.UUID
		runStatusID    int
	)
	err = tx.QueryRowContext(ctx, `
		SELECT run.submission_id, run.run_number, run.lease_owner,
			run.lease_token_hash, run.worker_id, run.worker_boot_id,
			run.lease_epoch, run.lease_until, run.status_id
		FROM submission_runs AS run
		JOIN submission_run_execution AS spec
			ON spec.submission_id = run.submission_id
			AND spec.run_number = run.run_number
		WHERE run.id = $1 AND spec.id = $2
		FOR UPDATE OF run`,
		lease.Dispatch.RunID, lease.Dispatch.RunID,
	).Scan(
		&submissionID, &runNumber, &leaseOwner,
		&leaseTokenHash, &workerID, &workerBootID,
		&leaseEpoch, &leaseUntil, &runStatusID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.ErrLeaseLost
	}
	if err != nil {
		return fmt.Errorf("lock cancelled judge lease: %w", err)
	}
	presentedHash := sha256.Sum256(lease.LeaseToken)
	if submissionID != lease.Dispatch.SubmissionID || runNumber != lease.Dispatch.RunNumber ||
		runStatusID != status.SubmissionCancelled {
		return ports.ErrLeaseLost
	}
	// A replay after the first committed acknowledgement is intentionally a
	// no-op. Clearing the run lease is the one-time capacity-release boundary.
	if !leaseUntil.Valid {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit cancelled lease acknowledgement replay: %w", err)
		}
		return nil
	}
	if !matchingLeaseTokenHash(leaseTokenHash, presentedHash) ||
		subtle.ConstantTimeCompare(lease.Attempt.LeaseTokenHash[:], presentedHash[:]) != 1 ||
		attemptIdentity(lease.Dispatch.RunID, leaseEpoch) != lease.Attempt.ID ||
		!constantTimeTextEqual(leaseOwner.String, lease.LeaseOwner) ||
		workerID != lease.Attempt.WorkerID || workerBootID != lease.Attempt.WorkerBootID {
		return ports.ErrLeaseLost
	}
	if err := clearCancelledRunLease(
		ctx, tx, lease.Dispatch.RunID, int64(lease.Attempt.AttemptNumber),
		presentedHash[:], now,
	); err != nil {
		return err
	}
	if err := releaseWorkerCapacity(ctx, tx, expiredJob{
		runID: lease.Dispatch.RunID, submissionID: submissionID, runNumber: runNumber,
		attempts: uint32(leaseEpoch), attemptID: lease.Attempt.ID,
		workerID: workerID, workerBootID: workerBootID,
	}, now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit cancelled lease acknowledgement: %w", err)
	}
	return nil
}

func cancelExpiredJob(
	ctx context.Context,
	tx *sql.Tx,
	value expiredJob,
	now time.Time,
) error {
	if value.phase == string(entity.PhaseCancelled) {
		runResult, runErr := tx.ExecContext(ctx, `
			UPDATE submission_runs
			SET lease_until = NULL, lease_owner = NULL, lease_token_hash = NULL,
				worker_id = NULL, worker_boot_id = NULL, heartbeat_at = NULL,
				updated_at = $4
			WHERE submission_id = $1 AND run_number = $2 AND lease_epoch = $3
				AND worker_id = $5 AND status_id = $6`,
			value.submissionID, value.runNumber, value.attempts, now,
			value.workerID, status.SubmissionCancelled,
		)
		if runErr != nil {
			return fmt.Errorf("close cancelled run lease: %w", runErr)
		}
		if affected, affectErr := runResult.RowsAffected(); affectErr != nil || affected != 1 {
			return ports.ErrLeaseLost
		}
	}
	return nil
}

func releaseWorkerCapacity(
	ctx context.Context,
	tx *sql.Tx,
	value expiredJob,
	now time.Time,
) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE judge_worker_instances
		SET free_capacity = LEAST(total_capacity, free_capacity + 1), updated_at = $3
		WHERE id = $1 AND boot_id = $2`,
		value.workerID, value.workerBootID, now,
	)
	if err != nil {
		return fmt.Errorf("release expired worker capacity: %w", err)
	}
	if affected, affectErr := result.RowsAffected(); affectErr != nil || affected != 1 {
		return ports.ErrWorkerBootLost
	}
	return nil
}

func retryExpiredJob(
	ctx context.Context,
	tx *sql.Tx,
	value expiredJob,
	retryAt time.Time,
	now time.Time,
) error {
	if err := queueSubmissionRun(ctx, tx, value.submissionID, value.runNumber, retryAt, now); err != nil {
		return err
	}
	return nil
}

// deadExpiredJob closes an exhausted run_number and writes its externally
// observable history in the same raw transaction as the attempt and capacity
// mutation performed by its caller. The fenced attempt and submission state
// provide the idempotency boundary for the reaper and explicit retry path.
func (repository *JobRepository) deadExpiredJob(
	ctx context.Context,
	tx *sql.Tx,
	value expiredJob,
	now time.Time,
) error {
	if repository == nil || repository.newID == nil || tx == nil {
		return ErrInvalidJobRepository
	}
	eventID := repository.newID()
	if eventID == uuid.Nil {
		return ErrInvalidJobRepository
	}
	var facts struct {
		runID             uuid.UUID
		originCID         string
		userID            uuid.UUID
		problemID         uuid.UUID
		problemVersionID  uuid.UUID
		testsetRevisionID uuid.UUID
		submittedAt       time.Time
		version           int64
		runStatusID       int
		activeRunID       uuid.NullUUID
		activeRunNumber   sql.NullInt64
		activeStatusID    sql.NullInt64
	}
	err := tx.QueryRowContext(ctx, `
		SELECT run.id, spec.origin_cid, spec.user_id, spec.problem_id,
			spec.problem_version_id, spec.testset_revision_id,
			submission.created_at, submission.version, run.status_id,
			active.id, active.run_number, active.status_id
		FROM submission_run_execution AS spec
		JOIN submissions AS submission ON submission.id = spec.submission_id
		JOIN submission_runs AS run
			ON run.submission_id = spec.submission_id
			AND run.run_number = spec.run_number
		LEFT JOIN LATERAL (
			SELECT id, run_number, status_id
			FROM submission_runs
			WHERE submission_id = submission.id
				AND status_id BETWEEN $4 AND $5
			ORDER BY run_number DESC
			LIMIT 1
		) AS active ON TRUE
		WHERE spec.id = $1 AND spec.submission_id = $2 AND spec.run_number = $3
			AND NOT EXISTS (
				SELECT 1 FROM submission_runs AS newer
				WHERE newer.submission_id = run.submission_id
					AND newer.run_number > run.run_number
			)
		-- submission and the latest run are locked to observe a stable version and state.
		FOR UPDATE OF submission, run`,
		value.runID, value.submissionID, value.runNumber,
		status.SubmissionAccepted, status.SubmissionOutputLimitExceeded,
	).Scan(
		&facts.runID, &facts.originCID, &facts.userID, &facts.problemID,
		&facts.problemVersionID, &facts.testsetRevisionID,
		&facts.submittedAt, &facts.version, &facts.runStatusID,
		&facts.activeRunID, &facts.activeRunNumber, &facts.activeStatusID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.ErrLeaseLost
	}
	if err != nil || facts.runID == uuid.Nil || facts.originCID == "" ||
		facts.userID == uuid.Nil || facts.problemID == uuid.Nil {
		return ErrInvalidJobRepository
	}
	if facts.runStatusID != status.SubmissionJudging {
		return ports.ErrLeaseLost
	}
	submissionResult, err := tx.ExecContext(ctx, `
		UPDATE submissions
		SET version = version + 1, updated_at = $3
		WHERE id = $1 AND version = $2`, value.submissionID, facts.version, now)
	if err != nil {
		return fmt.Errorf("close dead run_number: %w", err)
	}
	if affected, affectErr := submissionResult.RowsAffected(); affectErr != nil || affected != 1 {
		return ports.ErrLeaseLost
	}
	if err := failExpiredSubmissionRun(
		ctx, tx, value.submissionID, value.runNumber, int64(value.attempts), now,
	); err != nil {
		return err
	}
	previous := entity.SubmissionState{
		ID: value.submissionID, LatestRunNumber: value.runNumber,
		LatestPhase: phaseForStatus(facts.runStatusID), AggregateVersion: facts.version,
	}
	if facts.activeRunID.Valid {
		previous.ActiveRunID = uuidPointer(facts.activeRunID.UUID)
	}
	if facts.activeRunNumber.Valid {
		previous.ActiveRunNumber = int64Pointer(facts.activeRunNumber.Int64)
	}
	if facts.activeStatusID.Valid {
		if activeStatus, ok := status.SubmissionStateByID(int(facts.activeStatusID.Int64)); ok {
			verdict := entity.Verdict(activeStatus.Code)
			previous.ActiveVerdict = &verdict
		}
	}
	next := previous
	next.LatestPhase = entity.PhaseTerminal
	next.LatestOutcome = string(entity.VerdictSystemError)
	next.AggregateVersion++
	payload, marshalErr := json.Marshal(submissioncontract.SubmissionRunCompletedV1{
		EventID: eventID, SubmissionID: value.submissionID, UserID: facts.userID,
		ProblemID: facts.problemID, RunNumber: value.runNumber,
		RunID: facts.runID, ProblemVersionID: facts.problemVersionID,
		TestsetRevisionID: facts.testsetRevisionID, AggregateVersion: next.AggregateVersion,
		LatestPhase: string(next.LatestPhase), LatestOutcome: next.LatestOutcome,
		Verdict: string(entity.VerdictSystemError), PassedCount: 0, TotalCount: 0,
		BecameActive: false, PreviousActive: activeRunResultDTO(previous),
		ResultingActive: activeRunResultDTO(next), SubmittedAt: facts.submittedAt.UTC(),
		OccurredAt: now.UTC(), CorrelationID: facts.originCID,
	})
	if marshalErr != nil {
		return fmt.Errorf("marshal exhausted-run_number event: %w", marshalErr)
	}
	entry := audit.Entry{
		Action: "submission.system_error", Resource: submissioncontract.AggregateSubmission,
		ResourceID: value.submissionID.String(), Reason: "attempts_exhausted",
		Before:        map[string]any{"run_number": previous.LatestRunNumber, "phase": previous.LatestPhase, "outcome": previous.LatestOutcome},
		After:         map[string]any{"run_number": next.LatestRunNumber, "phase": next.LatestPhase, "outcome": next.LatestOutcome, "run_id": facts.runID.String(), "failure_classification": "infrastructure", "failure_code": "attempts_exhausted"},
		CorrelationID: facts.originCID, OccurredAt: now.UTC(),
	}
	if err := newDurableFinalizationJournal().Append(ctx, tx, []eventing.Event{{
		ID: eventID, Type: submissioncontract.EventSubmissionRunCompletedV1,
		AggregateType: submissioncontract.AggregateSubmission,
		AggregateID:   value.submissionID, AggregateVersion: next.AggregateVersion,
		CorrelationID: facts.originCID, Payload: payload, OccurredAt: now.UTC(),
	}}, entry); err != nil {
		return fmt.Errorf("journal exhausted run_number: %w", err)
	}
	return nil
}

func (repository *JobRepository) fullJitterBackoff(
	attempt uint32,
	initial time.Duration,
	maximum time.Duration,
) (time.Duration, error) {
	ceiling := initial
	for index := uint32(1); index < attempt && ceiling < maximum; index++ {
		if ceiling > maximum/2 {
			ceiling = maximum
		} else {
			ceiling *= 2
		}
	}
	if ceiling > maximum {
		ceiling = maximum
	}
	value, err := rand.Int(repository.random, big.NewInt(int64(ceiling)+1))
	if err != nil {
		return 0, fmt.Errorf("create retry jitter: %w", err)
	}
	return time.Duration(value.Int64()), nil
}

func (repository *JobRepository) TransitionPhase(
	ctx context.Context,
	lease ports.RunLease,
	expectedSubmissionVersion int64,
	next entity.Phase,
) (entity.SubmissionState, error) {
	if repository == nil || repository.db == nil || ctx == nil ||
		expectedSubmissionVersion < 1 || !phaseInFlight(next) {
		return entity.SubmissionState{}, ErrInvalidJobRepository
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return entity.SubmissionState{}, fmt.Errorf("begin judge phase transition: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return entity.SubmissionState{}, err
	}
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return entity.SubmissionState{}, err
	}
	locked, err := repository.lockFencedLease(ctx, tx, lease, now)
	if err != nil {
		return entity.SubmissionState{}, err
	}
	if locked.submissionVersion != expectedSubmissionVersion {
		return entity.SubmissionState{}, entity.ErrInvalidStateTransition
	}
	state := entity.SubmissionState{
		ID: locked.submissionID, LatestRunNumber: locked.runNumber,
		LatestPhase: next, AggregateVersion: locked.submissionVersion,
	}
	if err := state.Validate(); err != nil {
		return entity.SubmissionState{}, err
	}
	if err := tx.Commit(); err != nil {
		return entity.SubmissionState{}, fmt.Errorf("commit judge phase transition: %w", err)
	}
	return state, nil
}

func (repository *JobRepository) RecordRetry(
	ctx context.Context,
	lease ports.RunLease,
	failure ports.InfrastructureFailure,
) error {
	if repository == nil || repository.db == nil || ctx == nil ||
		!validJobCode(failure.Classification) ||
		!validJobCode(failure.Code) ||
		!validBoundedJobText(failure.Summary, 16<<10) ||
		failure.RetryAfter <= 0 ||
		failure.RetryAfter > maximumLeaseDuration {
		return ErrInvalidJobRepository
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("begin infrastructure retry: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return err
	}
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return err
	}
	retryAt := now.Add(failure.RetryAfter)
	// RecordRetry can move one leased job back into retry_wait. Acquire the
	// same transaction lock as intake before any durable lease row is locked.
	if err := takeBacklogAdmissionAdvisoryLock(ctx, tx); err != nil {
		return err
	}
	locked, err := repository.lockFencedLease(ctx, tx, lease, now)
	if err != nil {
		return err
	}
	expired := expiredJob{
		runID: lease.Dispatch.RunID, submissionID: locked.submissionID,
		runNumber: locked.runNumber, phase: locked.phase,
		attempts: locked.attempts, maxAttempts: locked.maxAttempts,
		attemptID: lease.Attempt.ID, workerID: lease.Attempt.WorkerID,
		workerBootID: lease.Attempt.WorkerBootID,
	}
	if locked.attempts >= locked.maxAttempts {
		if err := repository.deadExpiredJob(ctx, tx, expired, now); err != nil {
			return err
		}
	} else {
		if err := queueSubmissionRun(
			ctx, tx, locked.submissionID, locked.runNumber, retryAt, now,
		); err != nil {
			return err
		}
	}
	if err := releaseWorkerCapacity(ctx, tx, expired, now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit infrastructure retry: %w", err)
	}
	return nil
}

type fencedLeaseState struct {
	submissionID      uuid.UUID
	runID             uuid.UUID
	runNumber         int64
	attempts          uint32
	maxAttempts       uint32
	phase             string
	submissionVersion int64
}

func (repository *JobRepository) lockFencedLease(
	ctx context.Context,
	tx *sql.Tx,
	lease ports.RunLease,
	now time.Time,
) (fencedLeaseState, error) {
	if tx == nil || !validJobLeaseCapability(lease) {
		return fencedLeaseState{}, ErrInvalidJobRepository
	}
	var workerHeartbeat time.Time
	err := tx.QueryRowContext(ctx, `
		SELECT worker.heartbeat_at
		FROM judge_worker_instances AS worker
		WHERE worker.id = $1 AND worker.boot_id = $2
			AND NOT EXISTS (
				SELECT 1
				FROM judge_worker_instances AS newer
				WHERE newer.worker_key = worker.worker_key
					AND (
						newer.boot_started_at > worker.boot_started_at
						OR (
							newer.boot_started_at = worker.boot_started_at
							AND newer.id > worker.id
						)
					)
			)`,
		lease.Attempt.WorkerID, lease.Attempt.WorkerBootID,
	).Scan(&workerHeartbeat)
	if errors.Is(err, sql.ErrNoRows) {
		return fencedLeaseState{}, ports.ErrWorkerBootLost
	}
	if err != nil {
		return fencedLeaseState{}, fmt.Errorf("validate fenced worker boot: %w", err)
	}
	if workerHeartbeat.After(now) ||
		now.Sub(workerHeartbeat) > repository.freshness {
		return fencedLeaseState{}, ports.ErrWorkerBootLost
	}
	var (
		locked       fencedLeaseState
		owner        string
		storedHash   []byte
		leaseUntil   time.Time
		workerID     uuid.UUID
		workerBootID uuid.UUID
		statusID     int
		epoch        int64
	)
	err = tx.QueryRowContext(ctx, `
		SELECT run.submission_id, run.id, run.run_number,
			run.attempt_count, run.max_attempts,
			run.lease_owner, run.lease_token_hash, run.lease_until,
			run.worker_id, run.worker_boot_id, run.status_id, run.lease_epoch,
			submission.version
		FROM submission_run_execution AS spec
		JOIN submission_runs AS run
			ON run.submission_id = spec.submission_id
			AND run.run_number = spec.run_number
			AND NOT EXISTS (
				SELECT 1 FROM submission_runs AS newer
				WHERE newer.submission_id = run.submission_id
					AND newer.run_number > run.run_number
			)
		JOIN submissions AS submission ON submission.id = run.submission_id
		WHERE spec.id = $1
		FOR UPDATE OF submission, run`,
		lease.Dispatch.RunID,
	).Scan(
		&locked.submissionID, &locked.runID, &locked.runNumber,
		&locked.attempts, &locked.maxAttempts, &owner,
		&storedHash, &leaseUntil, &workerID, &workerBootID, &statusID,
		&epoch, &locked.submissionVersion,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return fencedLeaseState{}, ports.ErrLeaseLost
	}
	if err != nil {
		return fencedLeaseState{}, fmt.Errorf("lock fenced judge lease: %w", err)
	}
	presentedHash := sha256.Sum256(lease.LeaseToken)
	normalizedStoredHash := make([]byte, sha256.Size)
	copy(normalizedStoredHash, storedHash)
	hashMatches := subtle.ConstantTimeEq(int32(len(storedHash)), sha256.Size) &
		subtle.ConstantTimeCompare(normalizedStoredHash, presentedHash[:])
	localHashMatches := subtle.ConstantTimeCompare(
		lease.Attempt.LeaseTokenHash[:], presentedHash[:],
	)
	if statusID != status.SubmissionJudging || epoch != int64(lease.Attempt.AttemptNumber) ||
		attemptIdentity(lease.Dispatch.RunID, epoch) != lease.Attempt.ID || hashMatches != 1 ||
		localHashMatches != 1 || !constantTimeTextEqual(owner, lease.LeaseOwner) ||
		!leaseUntil.After(now) || locked.submissionID != lease.Dispatch.SubmissionID ||
		locked.runID != lease.Dispatch.RunID ||
		locked.runNumber != lease.Dispatch.RunNumber ||
		workerID != lease.Attempt.WorkerID ||
		workerBootID != lease.Attempt.WorkerBootID {
		return fencedLeaseState{}, ports.ErrLeaseLost
	}
	locked.phase = string(entity.PhaseClaimed)
	return locked, nil
}

func validJobLeaseCapability(lease ports.RunLease) bool {
	return lease.Dispatch.RunID != uuid.Nil && lease.Dispatch.SubmissionID != uuid.Nil &&
		lease.Attempt.ID != uuid.Nil &&
		lease.Attempt.WorkerID != uuid.Nil && lease.Attempt.WorkerBootID != uuid.Nil &&
		lease.LeaseOwner != "" && len(lease.LeaseOwner) <= 128 &&
		len(lease.LeaseToken) == leaseTokenBytes && !lease.LeaseUntil.IsZero() &&
		lease.RunExecution.RunID == lease.Dispatch.RunID &&
		lease.RunExecution.SubmissionID == lease.Dispatch.SubmissionID &&
		lease.RunExecution.RunNumber == lease.Dispatch.RunNumber &&
		lease.Attempt.RunID == lease.Dispatch.RunID &&
		lease.Attempt.SubmissionID == lease.Dispatch.SubmissionID &&
		lease.Attempt.RunNumber == lease.Dispatch.RunNumber
}

func attemptIdentity(runID uuid.UUID, epoch int64) uuid.UUID {
	if runID == uuid.Nil || epoch < 1 {
		return uuid.Nil
	}
	var value [8]byte
	binary.BigEndian.PutUint64(value[:], uint64(epoch))
	return uuid.NewSHA1(runID, value[:])
}

func matchingLeaseTokenHash(stored []byte, presented [sha256.Size]byte) bool {
	normalized := make([]byte, sha256.Size)
	copy(normalized, stored)
	return subtle.ConstantTimeEq(int32(len(stored)), sha256.Size) == 1 &&
		subtle.ConstantTimeCompare(normalized, presented[:]) == 1
}

func phaseInFlight(phase entity.Phase) bool {
	return phase == entity.PhaseCompiling || phase == entity.PhaseRunning ||
		phase == entity.PhaseFinalizing
}

func validBoundedJobText(value string, maximum int) bool {
	if len(value) == 0 || len(value) > maximum || !utf8.ValidString(value) ||
		strings.TrimSpace(value) != value {
		return false
	}
	for _, character := range value {
		if character == '\n' || character == '\r' || character == '\t' {
			continue
		}
		if unicode.IsControl(character) || unicode.In(character, unicode.Cf) {
			return false
		}
	}
	return true
}

func validJobCode(value string) bool {
	if len(value) == 0 || len(value) > 64 ||
		value[0] < 'a' || value[0] > 'z' {
		return false
	}
	for index := 1; index < len(value); index++ {
		character := value[index]
		if (character >= 'a' && character <= 'z') ||
			(character >= '0' && character <= '9') ||
			character == '.' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func constantTimeTextEqual(left, right string) bool {
	leftHash := sha256.Sum256([]byte(left))
	rightHash := sha256.Sum256([]byte(right))
	return subtle.ConstantTimeCompare(leftHash[:], rightHash[:]) == 1
}

func jobDatabaseNow(ctx context.Context, tx *sql.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRowContext(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("read database clock: %w", err)
	}
	return now.UTC(), nil
}

func takeClaimAdvisoryLock(ctx context.Context, tx *sql.Tx) error {
	var ignored any
	if err := tx.QueryRowContext(ctx, "SELECT pg_advisory_xact_lock($1)", claimAdvisoryLock).Scan(&ignored); err != nil {
		return fmt.Errorf("lock judge admission bounds: %w", err)
	}
	return nil
}

func takeBacklogAdmissionAdvisoryLock(ctx context.Context, tx *sql.Tx) error {
	var ignored any
	if err := tx.QueryRowContext(
		ctx,
		"SELECT pg_advisory_xact_lock($1)",
		submissioncontract.JudgeBacklogAdmissionAdvisoryLock,
	).Scan(&ignored); err != nil {
		return fmt.Errorf("lock judge backlog admission: %w", err)
	}
	return nil
}

func minInt(values ...int) int {
	minimum := values[0]
	for _, value := range values[1:] {
		if value < minimum {
			minimum = value
		}
	}
	return minimum
}

func wipeRepositoryLeaseTokens(leases []ports.RunLease) {
	for index := range leases {
		wipeBytes(leases[index].LeaseToken)
		leases[index].LeaseToken = nil
	}
}

func wipeBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

var _ ports.RunExecutionRepository = (*JobRepository)(nil)
