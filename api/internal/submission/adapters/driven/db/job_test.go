package db

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/status"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
	"github.com/huynhanx03/judgify/internal/tenantctx"
	"github.com/huynhanx03/judgify/internal/testutil"
)

func TestClaimCommitsExactCapabilityLeaseAttemptAndSubmissionTogether(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 0, 0, 0, time.UTC)
	rawToken := bytes.Repeat([]byte{0x42}, leaseTokenBytes)
	tokenHash := sha256.Sum256(rawToken)
	repository.random = bytes.NewReader(rawToken)
	attemptID := attemptIdentity(testutil.ID(18), 1)
	candidate := jobClaimTestCandidate(now)
	request := jobClaimTestRequest()

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	expectJobClaimAdvisoryLock(mock)
	expectCurrentClaimWorker(mock, now, 4)
	mock.ExpectQuery(exactClaimQueryPattern()).
		WithArgs(
			now,
			"contest",
			request.WorkerID,
			request.WorkerBootID,
			request.GlobalRunningLimit,
			request.PerUserRunningLimit,
			nil,
			status.SubmissionQueued,
			status.SubmissionJudging,
			status.SubmissionCancelled,
		).
		WillReturnRows(candidate.rows())
	mock.ExpectQuery(`UPDATE submission_runs\s+SET status_id = \$4.*RETURNING lease_epoch`).
		WithArgs(
			candidate.submissionID,
			int64(1),
			int64(1),
			status.SubmissionJudging,
			now.Add(request.LeaseDuration),
			request.LeaseOwner,
			exactByteArgument(tokenHash[:]),
			request.WorkerID,
			request.WorkerBootID,
			now,
			status.SubmissionQueued,
		).
		WillReturnRows(sqlmock.NewRows([]string{"lease_epoch"}).AddRow(int64(1)))
	mock.ExpectExec(`UPDATE judge_worker_instances\s+SET free_capacity = free_capacity -`).
		WithArgs(request.WorkerID, request.WorkerBootID, 1, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	leases, err := repository.Claim(jobRepositoryContext(t), request)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if len(leases) != 1 {
		t.Fatalf("Claim() leases = %d, want 1", len(leases))
	}
	lease := leases[0]
	if lease.Dispatch.RunID != candidate.runID ||
		lease.Attempt.ID != attemptID ||
		lease.LeaseOwner != request.LeaseOwner ||
		!bytes.Equal(lease.LeaseToken, rawToken) ||
		lease.Attempt.LeaseTokenHash != entity.LeaseTokenHash(tokenHash) ||
		lease.RunExecution.CompileCommandID != candidate.compileCommandID ||
		lease.RunExecution.RunCommandID != candidate.runCommandID ||
		lease.SubmissionVersion != 7 ||
		!lease.LeaseUntil.Equal(now.Add(request.LeaseDuration)) {
		t.Fatalf("Claim() lease = %#v, want exact committed claim", lease)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestClaimRollsBackAndWipesLeaseTokenWhenRunUpdateFails(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 5, 0, 0, time.UTC)
	tokenReader := &capturingLeaseReader{value: 0x24}
	repository.random = tokenReader
	repository.newID = func() uuid.UUID { return testutil.ID(91) }
	candidate := jobClaimTestCandidate(now)
	request := jobClaimTestRequest()
	insertErr := errors.New("run lease update failed")

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	expectJobClaimAdvisoryLock(mock)
	expectCurrentClaimWorker(mock, now, 1)
	mock.ExpectQuery(exactClaimQueryPattern()).
		WillReturnRows(candidate.rows())
	mock.ExpectQuery(`UPDATE submission_runs\s+SET status_id = \$4.*RETURNING lease_epoch`).WillReturnError(insertErr)
	mock.ExpectRollback()

	leases, err := repository.Claim(jobRepositoryContext(t), request)
	if !errors.Is(err, insertErr) {
		t.Fatalf("Claim() error = %v, want insert failure", err)
	}
	if leases != nil {
		t.Fatalf("Claim() returned leases after rollback: %#v", leases)
	}
	for index, value := range tokenReader.target {
		if value != 0 {
			t.Fatalf("rolled-back raw token byte %d was not wiped", index)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestClaimDeniesNonCurrentWorkerBootBeforeSelectingAnyJob(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 10, 0, 0, time.UTC)
	request := jobClaimTestRequest()

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	expectJobClaimAdvisoryLock(mock)
	mock.ExpectQuery(`SELECT worker\.claims_enabled.*NOT EXISTS.*newer\.worker_key`).
		WillReturnRows(sqlmock.NewRows([]string{
			"claims_enabled", "heartbeat_at", "free_capacity",
		}))
	mock.ExpectRollback()

	leases, err := repository.Claim(jobRepositoryContext(t), request)
	if !errors.Is(err, ports.ErrClaimDenied) {
		t.Fatalf("Claim() error = %v, want claim denied", err)
	}
	if leases != nil {
		t.Fatalf("Claim() leases = %#v, want nil", leases)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestHeartbeatRejectsWrongRawTokenBeforeAnyLeaseMutation(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 15, 0, 0, time.UTC)
	correctToken := bytes.Repeat([]byte{0x71}, leaseTokenBytes)
	wrongToken := bytes.Repeat([]byte{0x72}, leaseTokenBytes)
	correctHash := sha256.Sum256(correctToken)
	heartbeat := jobLeaseHeartbeat(wrongToken, now.Add(30*time.Second))

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	expectHeartbeatCurrentWorker(mock, now)
	mock.ExpectQuery(`SELECT run\.lease_owner, run\.lease_token_hash, run\.lease_until.*FROM submission_run_execution AS spec.*FOR UPDATE OF run`).
		WithArgs(heartbeat.RunID).
		WillReturnRows(sqlmock.NewRows([]string{
			"lease_owner", "lease_token_hash", "lease_until", "submission_id",
			"run_number", "status_id", "lease_epoch", "worker_id", "worker_boot_id",
		}).AddRow(
			"worker-a",
			correctHash[:],
			now.Add(time.Minute),
			testutil.ID(12),
			int64(1),
			status.SubmissionJudging,
			int64(1),
			heartbeat.WorkerID,
			heartbeat.WorkerBootID,
		))
	mock.ExpectRollback()

	_, err := repository.Heartbeat(jobRepositoryContext(t), heartbeat)
	if !errors.Is(err, ports.ErrLeaseLost) {
		t.Fatalf("Heartbeat() error = %v, want lease lost", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestHeartbeatExtendsOnlyExactCurrentAttemptAndRunNumber(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 20, 0, 0, time.UTC)
	token := bytes.Repeat([]byte{0x31}, leaseTokenBytes)
	hash := sha256.Sum256(token)
	heartbeat := jobLeaseHeartbeat(token, now.Add(30*time.Second))
	submissionID := testutil.ID(12)

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	expectHeartbeatCurrentWorker(mock, now)
	mock.ExpectQuery(`SELECT run\.lease_owner, run\.lease_token_hash, run\.lease_until.*FROM submission_run_execution AS spec.*FOR UPDATE OF run`).
		WithArgs(heartbeat.RunID).
		WillReturnRows(sqlmock.NewRows([]string{
			"lease_owner", "lease_token_hash", "lease_until", "submission_id",
			"run_number", "status_id", "lease_epoch", "worker_id", "worker_boot_id",
		}).AddRow(
			heartbeat.LeaseOwner,
			hash[:],
			now.Add(time.Minute),
			submissionID,
			int64(1),
			status.SubmissionJudging,
			int64(1),
			heartbeat.WorkerID,
			heartbeat.WorkerBootID,
		))
	mock.ExpectQuery(`UPDATE submission_runs\s+SET heartbeat_at = \$4.*RETURNING lease_until`).
		WithArgs(
			submissionID,
			int64(1),
			int64(1),
			now,
			heartbeat.ExtendTo,
			status.SubmissionJudging,
			heartbeat.WorkerID,
			heartbeat.WorkerBootID,
			heartbeat.LeaseOwner,
			exactByteArgument(hash[:]),
		).
		WillReturnRows(sqlmock.NewRows([]string{"lease_until"}).AddRow(heartbeat.ExtendTo))
	mock.ExpectCommit()

	acceptedUntil, err := repository.Heartbeat(jobRepositoryContext(t), heartbeat)
	if err != nil {
		t.Fatalf("Heartbeat() error = %v", err)
	}
	if !acceptedUntil.Equal(heartbeat.ExtendTo) {
		t.Fatalf(
			"Heartbeat() accepted deadline = %s, want %s",
			acceptedUntil,
			heartbeat.ExtendTo,
		)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestWorkerBootHeartbeatCannotReviveAnOlderBoot(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 25, 0, 0, time.UTC)
	heartbeat := ports.WorkerBootHeartbeat{
		WorkerID: testutil.ID(1), WorkerBootID: testutil.ID(2),
	}

	mock.ExpectBegin()
	expectJobDatabaseNow(mock, now)
	expectJobClaimAdvisoryLock(mock)
	mock.ExpectExec(`UPDATE judge_worker_instances AS worker.*NOT EXISTS`).
		WithArgs(heartbeat.WorkerID, heartbeat.WorkerBootID, now,
			status.SubmissionJudging, status.SubmissionCancelled).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	err := repository.HeartbeatWorkerBoot(context.Background(), heartbeat)
	if !errors.Is(err, ports.ErrWorkerBootLost) {
		t.Fatalf("HeartbeatWorkerBoot() error = %v, want worker boot lost", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestWorkerBootHeartbeatReconcilesPersistedLeaseCapacityBeforeClaim(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 26, 0, 0, time.UTC)
	heartbeat := ports.WorkerBootHeartbeat{
		WorkerID: testutil.ID(1), WorkerBootID: testutil.ID(2),
	}
	mock.ExpectBegin()
	expectJobDatabaseNow(mock, now)
	expectJobClaimAdvisoryLock(mock)
	mock.ExpectExec(`UPDATE judge_worker_instances AS worker.*FROM submission_runs AS run.*run\.status_id IN \(\$4, \$5\).*NOT EXISTS`).
		WithArgs(heartbeat.WorkerID, heartbeat.WorkerBootID, now,
			status.SubmissionJudging, status.SubmissionCancelled).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := repository.HeartbeatWorkerBoot(context.Background(), heartbeat); err != nil {
		t.Fatalf("HeartbeatWorkerBoot() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestTransitionPhaseUsesTheSameLeaseFenceAndOptimisticSubmissionVersion(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 27, 0, 0, time.UTC)
	lease := jobRepositoryTestLease(now)

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	expectFencedLeaseWorker(mock, now)
	expectFencedLeaseRow(mock, lease, now, 8, 1, 5)
	mock.ExpectCommit()

	state, err := repository.TransitionPhase(
		jobRepositoryContext(t),
		lease,
		8,
		entity.PhaseCompiling,
	)
	if err != nil {
		t.Fatalf("TransitionPhase() error = %v", err)
	}
	if state.ID != lease.Dispatch.SubmissionID ||
		state.LatestPhase != entity.PhaseCompiling ||
		state.AggregateVersion != 8 {
		t.Fatalf("TransitionPhase() state = %#v, want compiling version 8", state)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestRecordRetryClosesAttemptReturnsRunNumberAndReleasesCapacityAtomically(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 28, 0, 0, time.UTC)
	lease := jobRepositoryTestLease(now)
	failure := ports.InfrastructureFailure{
		Classification: "infrastructure",
		Code:           "sandbox_start_failed",
		Summary:        "sandbox supervisor did not start",
		RetryAfter:     time.Second,
	}

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	expectJobBacklogAdmissionAdvisoryLock(mock)
	expectFencedLeaseWorker(mock, now)
	expectFencedLeaseRow(mock, lease, now, 8, 1, 5)
	mock.ExpectExec(`UPDATE submission_runs\s+SET status_id = \$3.*retry_at = \$4`).
		WithArgs(lease.Dispatch.SubmissionID, lease.Dispatch.RunNumber,
			status.SubmissionQueued, now.Add(failure.RetryAfter), now,
			status.SubmissionJudging).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE judge_worker_instances\s+SET free_capacity = LEAST`).
		WithArgs(lease.Attempt.WorkerID, lease.Attempt.WorkerBootID, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := repository.RecordRetry(jobRepositoryContext(t), lease, failure); err != nil {
		t.Fatalf("RecordRetry() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestRecordRetryRejectsUnboundedOrLogForgingCodesBeforeDatabaseAccess(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 29, 0, 0, time.UTC)
	lease := jobRepositoryTestLease(now)
	for _, failure := range []ports.InfrastructureFailure{
		{
			Classification: "infrastructure\nforged",
			Code:           "sandbox_start_failed",
			Summary:        "bounded summary", RetryAfter: time.Second,
		},
		{
			Classification: "infrastructure",
			Code:           "Sandbox Start Failed",
			Summary:        "bounded summary", RetryAfter: time.Second,
		},
	} {
		if err := repository.RecordRetry(jobRepositoryContext(t), lease, failure); !errors.Is(err, ErrInvalidJobRepository) {
			t.Fatalf("RecordRetry() error = %v, want invalid operation", err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected SQL: %v", err)
	}
}

func TestAcknowledgeCancellationClosesTheFencedLeaseWithoutRetryOrFinalization(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 29, 30, 0, time.UTC)
	lease := jobRepositoryTestLease(now)
	hash := sha256.Sum256(lease.LeaseToken)

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	mock.ExpectQuery(`SELECT run\.submission_id, run\.run_number, run\.lease_owner.*FROM submission_runs AS run.*FOR UPDATE OF run`).
		WithArgs(lease.Dispatch.RunID, lease.Dispatch.RunID).
		WillReturnRows(sqlmock.NewRows([]string{
			"submission_id", "run_number", "lease_owner", "lease_token_hash",
			"worker_id", "worker_boot_id", "lease_epoch", "lease_until", "status_id",
		}).AddRow(
			lease.Dispatch.SubmissionID,
			lease.Dispatch.RunNumber,
			lease.LeaseOwner,
			hash[:],
			lease.Attempt.WorkerID,
			lease.Attempt.WorkerBootID,
			int64(lease.Attempt.AttemptNumber),
			now.Add(time.Minute),
			status.SubmissionCancelled,
		))
	mock.ExpectExec(`UPDATE submission_runs\s+SET lease_until = NULL.*WHERE id = \$1 AND lease_epoch = \$2`).
		WithArgs(lease.Dispatch.RunID, int64(lease.Attempt.AttemptNumber), exactByteArgument(hash[:]),
			now, status.SubmissionCancelled).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE judge_worker_instances\s+SET free_capacity = LEAST`).
		WithArgs(lease.Attempt.WorkerID, lease.Attempt.WorkerBootID, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := repository.AcknowledgeCancellation(jobRepositoryContext(t), lease); err != nil {
		t.Fatalf("AcknowledgeCancellation() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestAcknowledgeCancellationReplayDoesNotReleaseCapacityTwice(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 29, 31, 0, time.UTC)
	lease := jobRepositoryTestLease(now)

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	mock.ExpectQuery(`SELECT run\.submission_id, run\.run_number, run\.lease_owner.*FROM submission_runs AS run.*FOR UPDATE OF run`).
		WithArgs(lease.Dispatch.RunID, lease.Dispatch.RunID).
		WillReturnRows(sqlmock.NewRows([]string{
			"submission_id", "run_number", "lease_owner", "lease_token_hash",
			"worker_id", "worker_boot_id", "lease_epoch", "lease_until", "status_id",
		}).AddRow(
			lease.Dispatch.SubmissionID,
			lease.Dispatch.RunNumber,
			nil,
			nil,
			lease.Attempt.WorkerID,
			lease.Attempt.WorkerBootID,
			int64(lease.Attempt.AttemptNumber),
			nil,
			status.SubmissionCancelled,
		))
	mock.ExpectCommit()

	if err := repository.AcknowledgeCancellation(jobRepositoryContext(t), lease); err != nil {
		t.Fatalf("AcknowledgeCancellation() replay error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

func TestReaperPromotesRetriesAndReconcilesExpiredRetryDeadAndCancelledLeases(t *testing.T) {
	repository, mock := newJobSQLRepository(t)
	now := time.Date(2026, time.July, 28, 12, 30, 0, 0, time.UTC)
	repository.random = bytes.NewReader(make([]byte, 256))
	repository.newID = func() uuid.UUID { return testutil.ID(99) }
	retry := expiredJobTestRow(1, "claimed", 1, 5)

	mock.ExpectBegin()
	expectJobTenantScope(mock)
	expectJobDatabaseNow(mock, now)
	expectJobClaimAdvisoryLock(mock)
	expectJobBacklogAdmissionAdvisoryLock(mock)
	mock.ExpectQuery(`SELECT spec\.id, run\.submission_id, run\.run_number.*FROM submission_runs AS run.*FOR UPDATE OF run SKIP LOCKED`).
		WithArgs(now, 32, status.SubmissionCancelled, status.SubmissionJudging, status.SubmissionCancelled).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"run_id", "submission_id", "run_number", "phase",
				"attempt_count", "max_attempts", "worker_id", "worker_boot_id",
			}).
				AddRow(retry.values()...),
		)
	mock.ExpectExec(`UPDATE submission_runs\s+SET status_id = \$3.*retry_at = \$4`).
		WithArgs(retry.submissionID, retry.runNumber, status.SubmissionQueued,
			sqlmock.AnyArg(), now, status.SubmissionJudging).
		WillReturnResult(sqlmock.NewResult(0, 1))
	expectWorkerCapacityRelease(mock, retry, now)
	mock.ExpectCommit()

	result, err := repository.ReapExpired(jobRepositoryContext(t), ports.ReapRequest{
		Limit: 32, RetryInitial: time.Second, RetryMaximum: time.Minute,
	})
	if err != nil {
		t.Fatalf("ReapExpired() error = %v", err)
	}
	want := ports.ReapResult{Retried: 1}
	if result != want {
		t.Fatalf("ReapExpired() = %#v, want %#v", result, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL expectations: %v", err)
	}
}

type exactByteArgument []byte

type capturingLeaseReader struct {
	value  byte
	target []byte
}

func (reader *capturingLeaseReader) Read(destination []byte) (int, error) {
	for index := range destination {
		destination[index] = reader.value
	}
	reader.target = destination
	return len(destination), nil
}

func (expected exactByteArgument) Match(value driver.Value) bool {
	actual, ok := value.([]byte)
	return ok && bytes.Equal(actual, expected)
}

type claimTestCandidate struct {
	tenantID                uuid.UUID
	runID                   uuid.UUID
	submissionID            uuid.UUID
	userID                  uuid.UUID
	problemVersionID        uuid.UUID
	testsetRevisionID       uuid.UUID
	originCID               string
	createdAt               time.Time
	runtimeProfileVersion   string
	compilerVersion         string
	runtimeBootstrapVersion string
	compileCommandID        string
	runCommandID            string
	imageDigest             string
	manifestChecksum        string
	supervisorProtocol      string
	releaseID               string
	approvedManifest        string
	checkerImplementation   string
}

func jobClaimTestCandidate(now time.Time) claimTestCandidate {
	return claimTestCandidate{
		tenantID: testutil.ID(10),
		runID:    testutil.ID(18), submissionID: testutil.ID(12),
		userID:           testutil.ID(14),
		problemVersionID: testutil.ID(15), testsetRevisionID: testutil.ID(16),
		originCID: testutil.ID(17).String(), createdAt: now.Add(-time.Minute),
		runtimeProfileVersion:   "go-1.26.5-v1",
		compilerVersion:         "go1.26.5",
		runtimeBootstrapVersion: "bootstrap-v1",
		compileCommandID:        "go.compile.v1",
		runCommandID:            "go.run.v1",
		imageDigest:             "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		manifestChecksum:        "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		supervisorProtocol:      "supervisor-v1",
		releaseID:               "judge-release.test",
		approvedManifest:        "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
		checkerImplementation:   "sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
	}
}

func (candidate claimTestCandidate) rows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"tenant_id", "run_id", "submission_id", "run_number", "lane",
		"base_priority", "created_at", "attempts", "max_attempts", "origin_cid", "origin_traceparent",
		"submission_version", "spec_submission_id", "spec_run_number",
		"user_id", "problem_version_id", "testset_revision_id", "test_package_sha256", "test_count", "run_execution_protocol",
		"runtime_key", "runtime_profile_version", "compiler_version",
		"runtime_bootstrap_version", "compile_command_id", "run_command_id",
		"sandbox_image_digest",
		"artifact_manifest_version", "artifact_manifest_checksum",
		"supervisor_protocol_version", "checker_key", "checker_version",
		"release_id", "approved_release_manifest_checksum",
		"checker_implementation_checksum",
		"capability_profile_hash", "execution_checksum", "reward_snapshot_checksum",
	}).AddRow(
		candidate.tenantID,
		candidate.runID,
		candidate.submissionID,
		int64(1),
		"contest",
		100,
		candidate.createdAt,
		uint32(0),
		uint32(5),
		candidate.originCID,
		nil,
		int64(7),
		candidate.submissionID,
		int64(1),
		candidate.userID,
		candidate.problemVersionID,
		candidate.testsetRevisionID,
		bytes.Repeat([]byte{0x21}, sha256.Size),
		3,
		"run-execution.v1",
		"go",
		candidate.runtimeProfileVersion,
		candidate.compilerVersion,
		candidate.runtimeBootstrapVersion,
		candidate.compileCommandID,
		candidate.runCommandID,
		candidate.imageDigest,
		"manifest-v1",
		candidate.manifestChecksum,
		candidate.supervisorProtocol,
		"exact",
		"v1",
		candidate.releaseID,
		candidate.approvedManifest,
		candidate.checkerImplementation,
		"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		bytes.Repeat([]byte{0x11}, sha256.Size),
		bytes.Repeat([]byte{0x12}, sha256.Size),
	)
}

func jobClaimTestRequest() ports.RunClaimRequest {
	return ports.RunClaimRequest{
		WorkerID: testutil.ID(1), WorkerBootID: testutil.ID(2),
		LeaseOwner: "worker-a", LeaseDuration: 30 * time.Second,
		HeartbeatFreshness: 10 * time.Second, Capacity: 1,
		GlobalRunningLimit: 32, PerUserRunningLimit: 2,
	}
}

func jobLeaseHeartbeat(token []byte, extendTo time.Time) ports.LeaseHeartbeat {
	return ports.LeaseHeartbeat{
		RunID: testutil.ID(11), AttemptID: attemptIdentity(testutil.ID(11), 1),
		WorkerID: testutil.ID(1), WorkerBootID: testutil.ID(2),
		LeaseOwner: "worker-a", LeaseToken: token, ExtendTo: extendTo,
	}
}

func jobRepositoryTestLease(now time.Time) ports.RunLease {
	token := bytes.Repeat([]byte{0x41}, leaseTokenBytes)
	hash := sha256.Sum256(token)
	submissionID := testutil.ID(12)
	runID := testutil.ID(18)
	return ports.RunLease{
		Dispatch: entity.RunDispatch{
			SubmissionID: submissionID, RunID: runID, RunNumber: 1,
			Lane:      "regular",
			OriginCID: testutil.ID(17).String(),
		},
		Attempt: entity.RunAttempt{
			ID: attemptIdentity(runID, 1), SubmissionID: submissionID,
			RunNumber: 1, RunID: runID, AttemptNumber: 1,
			LeaseTokenHash: entity.LeaseTokenHash(hash),
			WorkerID:       testutil.ID(1), WorkerBootID: testutil.ID(2),
			State: entity.AttemptCreated, StartedAt: now,
		},
		RunExecution: ports.RunExecutionSnapshot{
			RunID: runID, SubmissionID: submissionID, RunNumber: 1,
			UserID: testutil.ID(14),
		},
		LeaseOwner: "worker-a", LeaseToken: token,
		LeaseUntil: now.Add(time.Minute), SubmissionVersion: 8,
		CreatedAt: now.Add(-time.Minute),
	}
}

type expiredJobTestValue struct {
	runID        uuid.UUID
	submissionID uuid.UUID
	runNumber    int64
	phase        string
	attempts     uint32
	maxAttempts  uint32
	workerID     uuid.UUID
	workerBootID uuid.UUID
}

func expiredJobTestRow(
	sequence int,
	phase string,
	attempts uint32,
	maxAttempts uint32,
) expiredJobTestValue {
	return expiredJobTestValue{
		runID:        testutil.ID(sequence*10 + 1),
		submissionID: testutil.ID(sequence*10 + 2),
		runNumber:    1, phase: phase, attempts: attempts, maxAttempts: maxAttempts,
		workerID:     testutil.ID(sequence*10 + 3),
		workerBootID: testutil.ID(sequence*10 + 4),
	}
}

func (value expiredJobTestValue) values() []driver.Value {
	return []driver.Value{
		value.runID, value.submissionID, value.runNumber, value.phase,
		value.attempts, value.maxAttempts, value.workerID, value.workerBootID,
	}
}

func newJobSQLRepository(t *testing.T) (*JobRepository, sqlmock.Sqlmock) {
	t.Helper()
	database, mock, err := sqlmock.New(
		sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp),
	)
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	repository, err := NewJobRepository(database, JobRepositoryConfig{
		HeartbeatFreshness: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewJobRepository() error = %v", err)
	}
	return repository, mock
}

func jobRepositoryContext(t *testing.T) context.Context {
	t.Helper()
	scope, err := tenantctx.Tenant(testutil.ID(10))
	if err != nil {
		t.Fatal(err)
	}
	return tenantctx.WithContext(context.Background(), scope)
}

func expectJobTenantScope(mock sqlmock.Sqlmock) {
	value := `{"` + testutil.ID(10).String() + `"}`
	mock.ExpectExec(`SELECT pg_catalog\.set_config\('app\.tenant_ids', \$1, true\)`).
		WithArgs(value).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectJobDatabaseNow(mock sqlmock.Sqlmock, now time.Time) {
	mock.ExpectQuery(`SELECT clock_timestamp\(\)`).
		WillReturnRows(sqlmock.NewRows([]string{"clock_timestamp"}).AddRow(now))
}

func expectJobClaimAdvisoryLock(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT pg_advisory_xact_lock`).
		WillReturnRows(sqlmock.NewRows([]string{"pg_advisory_xact_lock"}).AddRow(nil))
}

func expectJobBacklogAdmissionAdvisoryLock(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT pg_advisory_xact_lock`).
		WithArgs(submissioncontract.JudgeBacklogAdmissionAdvisoryLock).
		WillReturnRows(sqlmock.NewRows([]string{"pg_advisory_xact_lock"}).AddRow(nil))
}

func expectCurrentClaimWorker(mock sqlmock.Sqlmock, now time.Time, capacity int) {
	mock.ExpectQuery(`SELECT worker\.claims_enabled.*NOT EXISTS.*FOR UPDATE OF worker`).
		WillReturnRows(sqlmock.NewRows([]string{
			"claims_enabled", "heartbeat_at", "free_capacity",
		}).AddRow(true, now, capacity))
}

func expectHeartbeatCurrentWorker(mock sqlmock.Sqlmock, now time.Time) {
	mock.ExpectQuery(`SELECT worker\.heartbeat_at.*NOT EXISTS`).
		WithArgs(testutil.ID(1), testutil.ID(2)).
		WillReturnRows(sqlmock.NewRows([]string{"heartbeat_at"}).AddRow(now))
}

func expectFencedLeaseWorker(mock sqlmock.Sqlmock, now time.Time) {
	mock.ExpectQuery(`SELECT worker\.heartbeat_at.*NOT EXISTS`).
		WithArgs(testutil.ID(1), testutil.ID(2)).
		WillReturnRows(sqlmock.NewRows([]string{"heartbeat_at"}).AddRow(now))
}

func expectFencedLeaseRow(
	mock sqlmock.Sqlmock,
	lease ports.RunLease,
	now time.Time,
	version int64,
	attempts uint32,
	maxAttempts uint32,
) {
	hash := sha256.Sum256(lease.LeaseToken)
	mock.ExpectQuery(`SELECT run\.submission_id, run\.id, run\.run_number.*FOR UPDATE OF submission, run`).
		WithArgs(lease.Dispatch.RunID).
		WillReturnRows(sqlmock.NewRows([]string{
			"submission_id", "run_id", "run_number", "attempt_count", "max_attempts",
			"lease_owner", "lease_token_hash", "lease_until", "worker_id", "worker_boot_id",
			"status_id", "lease_epoch", "submission_version",
		}).AddRow(
			lease.Dispatch.SubmissionID,
			lease.Dispatch.RunID,
			lease.Dispatch.RunNumber,
			attempts,
			maxAttempts,
			lease.LeaseOwner,
			hash[:],
			now.Add(time.Minute),
			lease.Attempt.WorkerID,
			lease.Attempt.WorkerBootID,
			status.SubmissionJudging,
			int64(lease.Attempt.AttemptNumber),
			version,
		))
}

func exactClaimQueryPattern() string {
	return `SELECT.*FROM submission_run_execution AS s.*JOIN submission_runs AS run.*` +
		`capability\.probed_at >= evidence_worker\.boot_started_at.*` +
		`capability\.runtime_profile_version = s\.runtime_profile_version.*` +
		`capability\.compiler_version = s\.compiler_version.*` +
		`capability\.runtime_bootstrap_version = s\.runtime_bootstrap_version.*` +
		`capability\.compile_command_id = s\.compile_command_id.*` +
		`capability\.run_command_id = s\.run_command_id.*` +
		`capability\.image_digest = s\.sandbox_image_digest.*` +
		`capability\.manifest_checksum = s\.artifact_manifest_checksum.*` +
		`capability\.supervisor_protocol = s\.supervisor_protocol_version.*` +
		`capability\.checker_key = s\.checker_key.*` +
		`capability\.checker_version = s\.checker_version.*` +
		`capability\.capability_profile_hash = s\.capability_profile_hash.*` +
		`FOR UPDATE OF sub, run SKIP LOCKED`
}

func expectWorkerCapacityRelease(
	mock sqlmock.Sqlmock,
	value expiredJobTestValue,
	now time.Time,
) {
	mock.ExpectExec(`UPDATE judge_worker_instances\s+SET free_capacity = LEAST`).
		WithArgs(value.workerID, value.workerBootID, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
}
