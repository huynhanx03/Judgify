package judge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.uber.org/zap"

	"github.com/huynhanx03/judgify/internal/platform/correlation"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	"github.com/huynhanx03/judgify/internal/judge/checker"
	"github.com/huynhanx03/judgify/internal/judge/executor"
	"github.com/huynhanx03/judgify/internal/judge/supervisor"
	submissionports "github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
	"github.com/huynhanx03/judgify/internal/problem/testpackage"
	submissionentity "github.com/huynhanx03/judgify/internal/submission/domain"
	"github.com/huynhanx03/judgify/pkg/judging"
)

const maximumAttemptWallTime = 24 * time.Hour

var ErrLeaseExecutorInvalid = errors.New("durable lease executor: invalid operation")

type LeaseJobCoordinator interface {
	TransitionPhase(
		context.Context,
		submissionports.RunLease,
		int64,
		submissionentity.Phase,
	) (submissionentity.SubmissionState, error)
	RecordRetry(
		context.Context,
		submissionports.RunLease,
		submissionports.InfrastructureIncident,
	) error
}

type LeaseCompiler interface {
	Compile(
		context.Context,
		executor.CompileRequest,
	) (executor.CompileOutcome, error)
}

type LeaseTestcaseRunner interface {
	Run(
		context.Context,
		executor.TestcaseRequest,
	) (executor.CaseResult, error)
}

type LeaseTestPackageReader interface {
	Open(context.Context, uuid.UUID, [sha256.Size]byte) (*testpackage.Package, error)
}

type LeaseContestantFinalizer interface {
	FinalizeContestantEvaluation(
		context.Context,
		submissionports.FinalizationRequest,
	) (submissionports.FinalizationResult, error)
}

type CompiledArtifactReleaser interface {
	Release(context.Context, *executor.CompiledArtifact) error
}

// StagedArtifactReleaser adapts the executor's private staging lease to the
// application-level worker pipeline without exposing staging paths.
type StagedArtifactReleaser struct{}

func (StagedArtifactReleaser) Release(
	ctx context.Context,
	artifact *executor.CompiledArtifact,
) error {
	if artifact == nil {
		return executor.ErrInvalidArtifact
	}
	return artifact.Release(ctx)
}

type LeaseExecutorDependencies struct {
	Plans     submissionports.RunExecutionReader
	Packages  LeaseTestPackageReader
	Catalog   executor.RuntimeProfileCatalog
	Jobs      LeaseJobCoordinator
	Compiler  LeaseCompiler
	Testcases LeaseTestcaseRunner
	Finalizer LeaseContestantFinalizer
	Artifacts CompiledArtifactReleaser
}

type LeaseExecutorConfig struct {
	MaximumSourceBytes int64
	FileBytes          int64
	TmpfsBytes         int64
	DiagnosticBytes    int64
	OpenFiles          int64
	CleanupTimeout     time.Duration
}

// LeaseExecutor is the one production path from a fenced PostgreSQL lease to
// either an atomic contestant finalization or a durable infrastructure retry.
type LeaseExecutor struct {
	dependencies LeaseExecutorDependencies
	config       LeaseExecutorConfig
	now          func() time.Time
}

func NewDurableLeaseExecutor(
	dependencies LeaseExecutorDependencies,
	config LeaseExecutorConfig,
) (*LeaseExecutor, error) {
	if nilLeaseExecutionDependency(dependencies.Plans) ||
		nilLeaseExecutionDependency(dependencies.Packages) ||
		nilLeaseExecutionDependency(dependencies.Catalog) ||
		nilLeaseExecutionDependency(dependencies.Jobs) ||
		nilLeaseExecutionDependency(dependencies.Compiler) ||
		nilLeaseExecutionDependency(dependencies.Testcases) ||
		nilLeaseExecutionDependency(dependencies.Finalizer) ||
		nilLeaseExecutionDependency(dependencies.Artifacts) ||
		config.MaximumSourceBytes < 1 ||
		config.MaximumSourceBytes > judging.MaximumSourceCodeBytes ||
		config.FileBytes < config.MaximumSourceBytes ||
		config.FileBytes > 256<<20 ||
		config.TmpfsBytes < config.FileBytes ||
		config.TmpfsBytes > 512<<20 ||
		config.DiagnosticBytes < 1 ||
		config.DiagnosticBytes > 1<<20 ||
		config.OpenFiles < 16 ||
		config.OpenFiles > 1024 ||
		config.CleanupTimeout < time.Second ||
		config.CleanupTimeout > time.Minute {
		return nil, ErrLeaseExecutorInvalid
	}
	return &LeaseExecutor{
		dependencies: dependencies,
		config:       config,
		now:          func() time.Time { return time.Now().UTC() },
	}, nil
}

func (worker *LeaseExecutor) ExecuteLease(
	parent context.Context,
	lease submissionports.RunLease,
) error {
	if worker == nil || parent == nil || parent.Err() != nil ||
		validateExecutionLease(lease) != nil {
		return ErrLeaseExecutorInvalid
	}
	ctx := leaseLogContext(parent, lease)
	log := logger.FromContext(ctx)
	log.Debug("durable judge attempt preparation started")

	plan, err := worker.dependencies.Plans.ReadRunExecutionPlan(ctx, lease)
	if err != nil {
		return worker.handleInfrastructureFailure(
			ctx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "infrastructure",
				Code:           "judge_plan_read_failed",
				Summary:        "the immutable judge plan could not be verified",
			},
			err,
		)
	}
	bundle, err := worker.dependencies.Packages.Open(
		ctx,
		lease.TenantID,
		plan.TestPackageSHA256,
	)
	if err != nil {
		return worker.handleInfrastructureFailure(
			ctx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "test_package_unavailable",
				Summary:        "the pinned testcase package could not be verified",
			},
			err,
		)
	}
	defer func() { _ = bundle.Close() }()
	plan.Tests, err = judgeTestSpecs(plan.TestsetRevisionID, bundle.Manifest())
	if err == nil && len(plan.Tests) != plan.TestCount {
		err = submissionports.ErrRunExecutionIntegrity
	}
	if err != nil {
		return worker.handleInfrastructureFailure(
			ctx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "judge_plan_integrity_failed",
				Summary:        "the immutable judge plan failed worker validation",
			},
			err,
		)
	}
	plan.TestsetChecksum = plan.TestPackageSHA256
	if err := validateLeaseExecutionPlan(plan, lease); err != nil {
		return worker.handleInfrastructureFailure(
			ctx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "judge_plan_integrity_failed",
				Summary:        "the immutable judge plan failed worker validation",
			},
			err,
		)
	}
	profile, err := executor.ResolveRuntimeProfile(worker.dependencies.Catalog, plan)
	if err != nil {
		return worker.handleInfrastructureFailure(
			ctx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "capability",
				Code:           "runtime_profile_mismatch",
				Summary:        "the claimed runtime profile did not match the worker catalog",
			},
			err,
		)
	}
	implementationChecksum, implementationKnown := checker.ImplementationChecksum(
		checker.Identity{Key: plan.Checker.Key, Version: plan.Checker.Version},
	)
	if !implementationKnown ||
		implementationChecksum != plan.Release.CheckerImplementationChecksum ||
		implementationChecksum != plan.Checker.ImplementationChecksum {
		return worker.handleInfrastructureFailure(
			ctx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "checker_implementation_mismatch",
				Summary:        "the trusted checker implementation did not match the released plan",
			},
			ErrUntrustedExecution,
		)
	}
	builtinChecker, baseCheckerPolicy, err := checker.Configure(
		checker.Identity{Key: plan.Checker.Key, Version: plan.Checker.Version},
		plan.Checker.Config,
		problemcontract.MaximumTestAssetBytes,
		int64(plan.Limits.OutputBytes),
	)
	if err != nil {
		return worker.handleInfrastructureFailure(
			ctx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "capability",
				Code:           "checker_profile_mismatch",
				Summary:        "the claimed checker profile did not match the worker implementation",
			},
			err,
		)
	}
	attemptCtx, cancelAttempt := context.WithTimeout(
		ctx,
		time.Duration(plan.Limits.TotalAttemptWallMilliseconds)*time.Millisecond,
	)
	defer cancelAttempt()

	compiling, err := worker.transitionPhase(
		attemptCtx,
		lease,
		lease.SubmissionVersion,
		submissionentity.PhaseCompiling,
	)
	if err != nil {
		return worker.handleInfrastructureFailure(
			attemptCtx,
			parent,
			lease,
			phaseTransitionIncident("compiling"),
			err,
		)
	}

	source := []byte(plan.SourceCode)
	plan.SourceCode = ""
	compileCtx, compileSpan := otel.Tracer("judgify/judge").Start(attemptCtx, "judge.compile")
	compileOutcome, err := worker.dependencies.Compiler.Compile(
		compileCtx,
		executor.CompileRequest{
			Identity:           executionIdentity(lease),
			RuntimeProfile:     profile,
			Source:             source,
			SourceChecksum:     digestText(plan.SourceSHA256),
			MaximumSourceBytes: worker.config.MaximumSourceBytes,
			Limits:             worker.compileLimits(plan),
		},
	)
	compileSpan.End()
	clear(source)
	if err != nil {
		clearCompileOutcome(&compileOutcome)
		return worker.handleInfrastructureFailure(
			attemptCtx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "infrastructure",
				Code:           "compile_boundary_failed",
				Summary:        "the disposable compilation boundary failed",
			},
			err,
		)
	}
	if incident, validationErr := validateCompileOutcome(
		compileOutcome,
		lease,
		profile,
	); validationErr != nil {
		clearCompileOutcome(&compileOutcome)
		return worker.handleInfrastructureFailure(
			attemptCtx,
			parent,
			lease,
			incident,
			validationErr,
		)
	}
	switch compileOutcome.Status {
	case executor.CompileStatusRejected, executor.CompileStatusLimitExceeded:
		diagnostic := safeCompileDiagnostic(
			compileOutcome.Status,
			compileOutcome.Diagnostic,
			submissionentity.MaximumJudgeDiagnosticBytes,
		)
		clearCompileOutcome(&compileOutcome)
		finalizing, transitionErr := worker.transitionPhase(
			attemptCtx,
			lease,
			compiling.AggregateVersion,
			submissionentity.PhaseFinalizing,
		)
		if transitionErr != nil {
			return worker.handleInfrastructureFailure(
				attemptCtx,
				parent,
				lease,
				phaseTransitionIncident("finalizing"),
				transitionErr,
			)
		}
		return worker.finalizeContestant(
			attemptCtx,
			parent,
			lease,
			plan,
			finalizing.AggregateVersion,
			submissionentity.VerdictCompileError,
			nil,
			diagnostic,
		)
	case executor.CompileStatusSucceeded:
		if compileOutcome.Artifact == nil {
			clearCompileOutcome(&compileOutcome)
			return worker.handleInfrastructureFailure(
				attemptCtx,
				parent,
				lease,
				submissionports.InfrastructureIncident{
					Classification: "integrity",
					Code:           "compiled_artifact_missing",
					Summary:        "successful compilation produced no staged artifact",
				},
				executor.ErrCompileInfrastructure,
			)
		}
	default:
		clearCompileOutcome(&compileOutcome)
		return worker.handleInfrastructureFailure(
			attemptCtx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "compile_status_invalid",
				Summary:        "the compiler returned an unknown status",
			},
			ErrLeaseExecutorInvalid,
		)
	}

	artifact := compileOutcome.Artifact
	compileOutcome.Artifact = nil
	clearCompileOutcome(&compileOutcome)
	artifactOwned := true
	defer func() {
		if !artifactOwned {
			return
		}
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			worker.config.CleanupTimeout,
		)
		defer cancel()
		if releaseErr := worker.dependencies.Artifacts.Release(cleanupCtx, artifact); releaseErr != nil {
			log.Error("staged compiled artifact fallback cleanup failed", zap.Error(releaseErr))
		}
	}()

	running, err := worker.transitionPhase(
		attemptCtx,
		lease,
		compiling.AggregateVersion,
		submissionentity.PhaseRunning,
	)
	if err != nil {
		return worker.handleInfrastructureFailure(
			attemptCtx,
			parent,
			lease,
			phaseTransitionIncident("running"),
			err,
		)
	}
	casesCtx, casesSpan := otel.Tracer("judgify/judge").Start(attemptCtx, "judge.case_execution")
	evaluation, err := worker.executeCases(
		casesCtx,
		lease,
		plan,
		bundle,
		artifact,
		builtinChecker,
		baseCheckerPolicy,
	)
	casesSpan.End()
	if err != nil {
		return worker.handleInfrastructureFailure(
			attemptCtx,
			parent,
			lease,
			evaluation.incident,
			err,
		)
	}
	if err := worker.releaseArtifact(ctx, artifact); err != nil {
		return worker.handleInfrastructureFailure(
			attemptCtx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "infrastructure",
				Code:           "artifact_cleanup_failed",
				Summary:        "the staged compiled artifact could not be removed",
			},
			err,
		)
	}
	artifactOwned = false

	finalizing, err := worker.transitionPhase(
		attemptCtx,
		lease,
		running.AggregateVersion,
		submissionentity.PhaseFinalizing,
	)
	if err != nil {
		return worker.handleInfrastructureFailure(
			attemptCtx,
			parent,
			lease,
			phaseTransitionIncident("finalizing"),
			err,
		)
	}
	return worker.finalizeContestant(
		attemptCtx,
		parent,
		lease,
		plan,
		finalizing.AggregateVersion,
		evaluation.verdict,
		evaluation.results,
		nil,
	)
}

type caseEvaluation struct {
	verdict  submissionentity.Verdict
	results  []submissionports.RunTestResult
	incident submissionports.InfrastructureIncident
}

func (worker *LeaseExecutor) executeCases(
	ctx context.Context,
	lease submissionports.RunLease,
	plan submissionports.RunExecutionPlan,
	bundle *testpackage.Package,
	artifact *executor.CompiledArtifact,
	builtinChecker checker.Checker,
	basePolicy checker.Policy,
) (caseEvaluation, error) {
	evaluation := caseEvaluation{
		verdict: submissionentity.VerdictAccepted,
		results: make([]submissionports.RunTestResult, 0, len(plan.Tests)),
	}
	manifest := bundle.Manifest()
	skipGroup := -1
	for _, test := range plan.Tests {
		if skipGroup == test.GroupIndex {
			continue
		}
		if skipGroup >= 0 && skipGroup != test.GroupIndex {
			skipGroup = -1
		}
		caseData, err := bundle.ReadCase(test.GroupIndex, test.OrderIndex)
		if err != nil {
			evaluation.incident = submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "test_package_case_read_failed",
				Summary:        "a testcase could not be read from the pinned package",
			}
			return evaluation, err
		}
		if !packageCaseMatchesSpec(manifest, caseData, test) {
			clear(caseData.Input)
			clear(caseData.ExpectedOutput)
			evaluation.incident = submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "test_package_case_mismatch",
				Summary:        "a testcase package entry did not match the immutable judge plan",
			}
			return evaluation, submissionports.ErrRunCaseIntegrity
		}
		input := caseData.Input
		expected := caseData.ExpectedOutput

		startedAt := worker.now()
		caseResult, err := worker.dependencies.Testcases.Run(
			ctx,
			executor.TestcaseRequest{
				Identity:   executionIdentity(lease),
				TestcaseID: test.RevisionID,
				Artifact:   artifact,
				Input:      input,
				Limits:     worker.testcaseLimits(plan),
			},
		)
		clear(input)
		endedAt := worker.now()
		if err != nil {
			clear(expected)
			clearCaseResult(&caseResult)
			evaluation.incident = submissionports.InfrastructureIncident{
				Classification: "infrastructure",
				Code:           "testcase_boundary_failed",
				Summary:        "a disposable testcase boundary failed",
			}
			return evaluation, err
		}
		if caseResult.TestcaseID != test.RevisionID {
			clear(expected)
			clearCaseResult(&caseResult)
			evaluation.incident = submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "testcase_result_mismatch",
				Summary:        "a testcase result did not match its execution request",
			}
			return evaluation, ErrUntrustedExecution
		}

		checked := checker.Result{}
		if executionNeedsChecker(caseResult.Execution) {
			policy := basePolicy
			policy.MaximumExpectedBytes = maxInt64(1, test.OutputBytes)
			checked, err = builtinChecker.Check(
				ctx,
				bytes.NewReader(expected),
				bytes.NewReader(caseResult.Output),
				policy,
			)
			if err != nil {
				clear(expected)
				clearCaseResult(&caseResult)
				evaluation.incident = submissionports.InfrastructureIncident{
					Classification: "integrity",
					Code:           "trusted_checker_failed",
					Summary:        "the trusted checker could not evaluate testcase output",
				}
				return evaluation, err
			}
		}
		clear(expected)
		verdict, err := Classify(caseResult.Execution, checked)
		if err != nil {
			clearCaseResult(&caseResult)
			evaluation.incident = submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "execution_evidence_invalid",
				Summary:        "sandbox execution evidence failed trusted validation",
			}
			return evaluation, err
		}
		result, err := buildRunTestResult(
			plan,
			test,
			len(evaluation.results),
			verdict,
			checked,
			caseResult,
			startedAt,
			endedAt,
		)
		clearCaseResult(&caseResult)
		if err != nil {
			evaluation.incident = submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "testcase_result_invalid",
				Summary:        "structured testcase evidence failed validation",
			}
			return evaluation, err
		}
		evaluation.results = append(evaluation.results, result)
		if verdict != submissionentity.VerdictAccepted {
			if evaluation.verdict == submissionentity.VerdictAccepted {
				evaluation.verdict = verdict
			}
			if test.StopOnFailure {
				skipGroup = test.GroupIndex
			}
		}
	}
	if len(evaluation.results) == 0 {
		evaluation.incident = submissionports.InfrastructureIncident{
			Classification: "integrity",
			Code:           "testcase_execution_empty",
			Summary:        "the judge plan produced no testcase execution",
		}
		return evaluation, ErrLeaseExecutorInvalid
	}
	return evaluation, nil
}

func (worker *LeaseExecutor) finalizeContestant(
	ctx context.Context,
	parent context.Context,
	lease submissionports.RunLease,
	plan submissionports.RunExecutionPlan,
	expectedVersion int64,
	verdict submissionentity.Verdict,
	results []submissionports.RunTestResult,
	compileDiagnostic *string,
) error {
	// A run is the durable evaluation identity. Reusing it here makes the
	// result, fencing lease, testcase rows, and active submission pointer refer
	// to the same execution rather than creating a second runResult identity.
	passed, maximumTime, maximumMemory := aggregateTestResults(results)
	attemptID := lease.Attempt.ID
	runResult := submissionentity.RunResult{
		SubmissionID:                    plan.SubmissionID,
		RunNumber:                       plan.RunNumber,
		RunID:                           plan.RunID,
		ProblemVersionID:                plan.ProblemVersionID,
		TestsetRevisionID:               plan.TestsetRevisionID,
		Verdict:                         verdict,
		PassedCount:                     passed,
		TotalCount:                      len(plan.Tests),
		MaximumTimeMilliseconds:         maximumTime,
		MaximumMemoryKilobytes:          maximumMemory,
		CompileDiagnosticSummary:        compileDiagnostic,
		RunExecutionChecksum:            plan.SpecChecksum,
		RewardSnapshot:                  append(json.RawMessage(nil), plan.RewardFacts...),
		RewardSnapshotChecksum:          plan.RewardChecksum,
		RuntimeProfileVersion:           plan.Runtime.ProfileVersion,
		CompilerVersion:                 plan.Runtime.CompilerVersion,
		RuntimeBootstrapVersion:         plan.Runtime.BootstrapVersion,
		SupervisorProtocolVersion:       plan.Runtime.SupervisorProtocol,
		SandboxImageDigest:              plan.Runtime.SandboxImageDigest,
		ArtifactManifestChecksum:        plan.Runtime.ArtifactManifestChecksum,
		ReleaseID:                       plan.Release.ID,
		ApprovedReleaseManifestChecksum: plan.Release.ApprovedManifestChecksum,
		CheckerImplementationChecksum:   plan.Release.CheckerImplementationChecksum,
		WinningAttemptID:                &attemptID,
		CompletedAt:                     worker.now(),
		OriginCID:                       plan.OriginCID,
	}
	finalizeCtx, finalizeSpan := otel.Tracer("judgify/judge").Start(ctx, "judge.finalize")
	_, err := worker.dependencies.Finalizer.FinalizeContestantEvaluation(
		finalizeCtx,
		submissionports.FinalizationRequest{
			Lease:                     lease,
			ExpectedSubmissionVersion: expectedVersion,
			RunResult:                 runResult,
			TestResults:               results,
		},
	)
	finalizeSpan.End()
	if err != nil {
		return worker.handleInfrastructureFailure(
			ctx,
			parent,
			lease,
			submissionports.InfrastructureIncident{
				Classification: "infrastructure",
				Code:           "runResult_finalization_failed",
				Summary:        "the atomic runResult finalization did not commit",
			},
			err,
		)
	}
	logger.FromContext(ctx).Info(
		"durable judge attempt finalized",
		zap.String("verdict", string(verdict)),
		zap.Int("passed_count", passed),
		zap.Int("total_count", len(plan.Tests)),
	)
	return nil
}

func (worker *LeaseExecutor) handleInfrastructureFailure(
	ctx context.Context,
	parent context.Context,
	lease submissionports.RunLease,
	incident submissionports.InfrastructureIncident,
	cause error,
) error {
	if parent.Err() != nil {
		return parent.Err()
	}
	if errors.Is(cause, submissionports.ErrLeaseLost) ||
		errors.Is(cause, submissionports.ErrLeaseCancelled) ||
		errors.Is(cause, submissionports.ErrWorkerBootLost) ||
		errors.Is(cause, submissionports.ErrFinalizationConflict) {
		return cause
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		incident = submissionports.InfrastructureIncident{
			Classification: "infrastructure",
			Code:           "attempt_deadline_exceeded",
			Summary:        "the total judge attempt deadline was exceeded",
		}
	}
	log := logger.FromContext(ctx).With(
		zap.String("failure_classification", incident.Classification),
		zap.String("failure_code", incident.Code),
	)
	// Compiler and sandbox failures can wrap contestant-controlled diagnostics.
	// Keep the stable incident classification and concrete Go error type, never
	// the raw error string, source excerpt, command output, or sandbox payload.
	log.Warn(
		"durable judge attempt entering retry policy",
		zap.String("cause_type", fmt.Sprintf("%T", cause)),
	)
	retryContext := leaseLogContext(parent, lease)
	if err := worker.dependencies.Jobs.RecordRetry(retryContext, lease, incident); err != nil {
		log.Error("durable judge retry recording failed", zap.Error(err))
		return errors.Join(cause, err)
	}
	return nil
}

func (worker *LeaseExecutor) transitionPhase(
	ctx context.Context,
	lease submissionports.RunLease,
	expectedVersion int64,
	phase submissionentity.Phase,
) (submissionentity.SubmissionState, error) {
	state, err := worker.dependencies.Jobs.TransitionPhase(
		ctx,
		lease,
		expectedVersion,
		phase,
	)
	if err != nil {
		return submissionentity.SubmissionState{}, err
	}
	if state.ID != lease.Dispatch.SubmissionID ||
		state.LatestRunNumber != lease.Dispatch.RunNumber ||
		state.LatestPhase != phase ||
		state.AggregateVersion != expectedVersion ||
		state.LatestOutcome != "" {
		return submissionentity.SubmissionState{}, ErrLeaseExecutorInvalid
	}
	return state, nil
}

func (worker *LeaseExecutor) releaseArtifact(
	ctx context.Context,
	artifact *executor.CompiledArtifact,
) error {
	cleanupCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		worker.config.CleanupTimeout,
	)
	defer cancel()
	return worker.dependencies.Artifacts.Release(cleanupCtx, artifact)
}

func (worker *LeaseExecutor) compileLimits(
	plan submissionports.RunExecutionPlan,
) supervisor.ResourceLimits {
	return supervisor.ResourceLimits{
		WallTime:        time.Duration(plan.Limits.CompileWallTimeMilliseconds) * time.Millisecond,
		CPUTime:         time.Duration(plan.Limits.CompileCPUTimeMilliseconds) * time.Millisecond,
		MemoryBytes:     int64(plan.Limits.MemoryKilobytes) << 10,
		Pids:            int64(plan.Limits.ProcessCount),
		OutputBytes:     int64(plan.Limits.OutputBytes),
		DiagnosticBytes: worker.config.DiagnosticBytes,
		FileBytes:       worker.config.FileBytes,
		TmpfsBytes:      worker.config.TmpfsBytes,
		OpenFiles:       worker.config.OpenFiles,
	}
}

func (worker *LeaseExecutor) testcaseLimits(
	plan submissionports.RunExecutionPlan,
) supervisor.ResourceLimits {
	return supervisor.ResourceLimits{
		WallTime:        time.Duration(plan.Limits.WallTimeMilliseconds) * time.Millisecond,
		CPUTime:         time.Duration(plan.Limits.CPUTimeMilliseconds) * time.Millisecond,
		MemoryBytes:     int64(plan.Limits.MemoryKilobytes) << 10,
		Pids:            int64(plan.Limits.ProcessCount),
		OutputBytes:     int64(plan.Limits.OutputBytes),
		DiagnosticBytes: worker.config.DiagnosticBytes,
		FileBytes:       worker.config.FileBytes,
		TmpfsBytes:      worker.config.TmpfsBytes,
		OpenFiles:       worker.config.OpenFiles,
	}
}

func validateExecutionLease(lease submissionports.RunLease) error {
	if lease.Dispatch.RunID == uuid.Nil ||
		lease.Dispatch.SubmissionID == uuid.Nil ||
		lease.Dispatch.RunNumber < 1 ||
		lease.Dispatch.OriginCID == "" ||
		lease.Attempt.ID == uuid.Nil ||
		lease.Attempt.RunID != lease.Dispatch.RunID ||
		lease.Attempt.SubmissionID != lease.Dispatch.SubmissionID ||
		lease.Attempt.RunNumber != lease.Dispatch.RunNumber ||
		lease.Attempt.AttemptNumber < 1 ||
		lease.Attempt.WorkerID == uuid.Nil ||
		lease.Attempt.WorkerBootID == uuid.Nil ||
		lease.RunExecution.RunID != lease.Dispatch.RunID ||
		lease.RunExecution.SubmissionID != lease.Dispatch.SubmissionID ||
		lease.RunExecution.RunNumber != lease.Dispatch.RunNumber ||
		lease.RunExecution.ReleaseID == "" ||
		lease.RunExecution.ApprovedManifestChecksum == "" ||
		lease.RunExecution.CheckerImplementationChecksum == "" ||
		lease.LeaseOwner == "" ||
		len(lease.LeaseToken) != sha256.Size ||
		lease.SubmissionVersion < 1 ||
		correlation.Validate(lease.Dispatch.OriginCID) != nil {
		return ErrLeaseExecutorInvalid
	}
	return nil
}

func validateLeaseExecutionPlan(
	plan submissionports.RunExecutionPlan,
	lease submissionports.RunLease,
) error {
	if plan.RunID != lease.Dispatch.RunID ||
		plan.SubmissionID != lease.Dispatch.SubmissionID ||
		plan.RunNumber != lease.Dispatch.RunNumber ||
		plan.UserID != lease.RunExecution.UserID ||
		plan.ProblemID == uuid.Nil ||
		plan.ProblemVersionID != lease.RunExecution.ProblemVersionID ||
		plan.TestsetRevisionID != lease.RunExecution.TestsetRevisionID ||
		plan.SourceSHA256 != sha256.Sum256([]byte(plan.SourceCode)) ||
		judging.ValidateSourceCode(plan.SourceCode) != nil ||
		plan.SpecChecksum == ([32]byte{}) ||
		plan.RewardChecksum == ([32]byte{}) ||
		plan.TestsetChecksum == ([32]byte{}) ||
		plan.TestPackageSHA256 == ([32]byte{}) ||
		plan.OriginCID != lease.Dispatch.OriginCID ||
		len(plan.RewardFacts) == 0 ||
		len(plan.RewardFacts) > problemcontract.MaximumRewardSnapshotJSONBytes ||
		!json.Valid(plan.RewardFacts) ||
		plan.TestCount < 1 ||
		plan.TestCount > problemcontract.MaximumTestCases ||
		len(plan.Tests) != plan.TestCount ||
		len(plan.Tests) > problemcontract.MaximumTestCases ||
		!validJudgeExecutionLimits(plan.Limits, len(plan.Tests)) {
		return submissionports.ErrRunExecutionIntegrity
	}
	var rewardObject map[string]json.RawMessage
	if json.Unmarshal(plan.RewardFacts, &rewardObject) != nil || rewardObject == nil {
		return submissionports.ErrRunExecutionIntegrity
	}
	seenRevisions := make(map[uuid.UUID]struct{}, len(plan.Tests))
	seenStableCases := make(map[uuid.UUID]struct{}, len(plan.Tests))
	groupIDs := make(map[int]uuid.UUID)
	groupStop := make(map[int]bool)
	expectedGroup := 0
	expectedCase := 0
	for index, test := range plan.Tests {
		if index == 0 {
			expectedGroup = test.GroupIndex
		} else if test.GroupIndex != expectedGroup {
			if test.GroupIndex != expectedGroup+1 {
				return submissionports.ErrRunExecutionIntegrity
			}
			expectedGroup = test.GroupIndex
			expectedCase = 0
		}
		if test.RevisionID == uuid.Nil ||
			test.TestCaseID == uuid.Nil ||
			test.GroupID == uuid.Nil ||
			test.GroupIndex < 0 ||
			test.GroupIndex >= problemcontract.MaximumTestcaseGroups ||
			test.OrderIndex != expectedCase ||
			!problemcontract.IsTestKind(test.Kind) ||
			test.InputAssetID == uuid.Nil ||
			test.OutputAssetID == uuid.Nil ||
			test.InputSHA256 == ([32]byte{}) ||
			test.OutputSHA256 == ([32]byte{}) ||
			!problemcontract.IsAssetEncoding(test.InputEncoding) ||
			!problemcontract.IsAssetEncoding(test.OutputEncoding) ||
			test.InputBytes < 0 ||
			test.InputBytes > problemcontract.MaximumTestAssetBytes ||
			test.OutputBytes < 0 ||
			test.OutputBytes > problemcontract.MaximumTestAssetBytes {
			return submissionports.ErrRunExecutionIntegrity
		}
		if groupID, exists := groupIDs[test.GroupIndex]; exists {
			if groupID != test.GroupID || groupStop[test.GroupIndex] != test.StopOnFailure {
				return submissionports.ErrRunExecutionIntegrity
			}
		} else {
			groupIDs[test.GroupIndex] = test.GroupID
			groupStop[test.GroupIndex] = test.StopOnFailure
		}
		if _, duplicate := seenRevisions[test.RevisionID]; duplicate {
			return submissionports.ErrRunExecutionIntegrity
		}
		if _, duplicate := seenStableCases[test.TestCaseID]; duplicate {
			return submissionports.ErrRunExecutionIntegrity
		}
		seenRevisions[test.RevisionID] = struct{}{}
		seenStableCases[test.TestCaseID] = struct{}{}
		expectedCase++
	}
	if plan.Tests[0].GroupIndex != 0 {
		return submissionports.ErrRunExecutionIntegrity
	}
	return nil
}

func judgeTestSpecs(
	testsetID uuid.UUID,
	manifest testpackage.Manifest,
) ([]submissionports.RunTestSpec, error) {
	if testsetID == uuid.Nil || len(manifest.Groups) == 0 ||
		len(manifest.Groups) > problemcontract.MaximumTestcaseGroups {
		return nil, submissionports.ErrRunExecutionIntegrity
	}
	var total int
	tests := make([]submissionports.RunTestSpec, 0, problemcontract.MaximumTestCases)
	for groupIndex, group := range manifest.Groups {
		if len(group.Cases) == 0 {
			return nil, submissionports.ErrRunExecutionIntegrity
		}
		groupID := packageExecutionID(testsetID, "group", groupIndex, 0)
		for caseIndex, testcase := range group.Cases {
			total++
			if total > problemcontract.MaximumTestCases ||
				!problemcontract.IsTestKind(testcase.Kind) {
				return nil, submissionports.ErrRunExecutionIntegrity
			}
			inputDigest, inputOK := packageDigest(testcase.Input.SHA256)
			outputDigest, outputOK := packageDigest(testcase.Expected.SHA256)
			if !inputOK || !outputOK || testcase.Input.Size < 0 ||
				testcase.Input.Size > problemcontract.MaximumTestAssetBytes ||
				testcase.Expected.Size < 0 ||
				testcase.Expected.Size > problemcontract.MaximumTestAssetBytes {
				return nil, submissionports.ErrRunExecutionIntegrity
			}
			tests = append(tests, submissionports.RunTestSpec{
				RevisionID:     packageExecutionID(testsetID, "case", groupIndex, caseIndex),
				TestCaseID:     packageExecutionID(testsetID, "lineage", groupIndex, caseIndex),
				GroupID:        groupID,
				GroupIndex:     groupIndex,
				OrderIndex:     caseIndex,
				Kind:           testcase.Kind,
				InputAssetID:   packageAssetID(inputDigest),
				OutputAssetID:  packageAssetID(outputDigest),
				InputSHA256:    inputDigest,
				OutputSHA256:   outputDigest,
				InputEncoding:  problemcontract.AssetEncodingIdentity,
				OutputEncoding: problemcontract.AssetEncodingIdentity,
				InputBytes:     testcase.Input.Size,
				OutputBytes:    testcase.Expected.Size,
				StopOnFailure:  group.StopOnFailure,
			})
		}
	}
	return tests, nil
}

func packageExecutionID(testsetID uuid.UUID, kind string, groupIndex, caseIndex int) uuid.UUID {
	name := fmt.Sprintf("judgify:test-package:v1:%s:%s:%d:%d", testsetID, kind, groupIndex, caseIndex)
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(name))
}

func packageAssetID(digest [sha256.Size]byte) uuid.UUID {
	return packageExecutionID(
		uuid.Nil,
		"asset:"+hex.EncodeToString(digest[:]),
		0,
		0,
	)
}

func packageDigest(value string) ([sha256.Size]byte, bool) {
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		return [sha256.Size]byte{}, false
	}
	var digest [sha256.Size]byte
	copy(digest[:], decoded)
	return digest, digest != ([sha256.Size]byte{})
}

func validJudgeExecutionLimits(
	limits submissionports.RunLimits,
	testCount int,
) bool {
	if testCount < 1 ||
		limits.TotalAttemptWallMilliseconds < 1 ||
		int64(limits.TotalAttemptWallMilliseconds) >
			int64(maximumAttemptWallTime/time.Millisecond) {
		return false
	}
	expectedTotal := int64(limits.CompileWallTimeMilliseconds) +
		int64(limits.WallTimeMilliseconds)*int64(testCount)
	if expectedTotal < int64(limits.CompileWallTimeMilliseconds) ||
		expectedTotal > int64(maximumAttemptWallTime/time.Millisecond) ||
		int64(limits.TotalAttemptWallMilliseconds) != expectedTotal {
		return false
	}
	total := time.Duration(limits.TotalAttemptWallMilliseconds) * time.Millisecond
	return limits.CPUTimeMilliseconds >= problemcontract.MinimumCPUTimeLimitMilliseconds &&
		limits.CPUTimeMilliseconds <= problemcontract.MaximumCPUTimeLimitMilliseconds &&
		limits.WallTimeMilliseconds >= limits.CPUTimeMilliseconds &&
		limits.WallTimeMilliseconds <= problemcontract.MaximumWallTimeLimitMilliseconds &&
		limits.MemoryKilobytes >= problemcontract.MinimumMemoryLimitKilobytes &&
		limits.MemoryKilobytes <= problemcontract.MaximumMemoryLimitKilobytes &&
		limits.OutputBytes >= problemcontract.MinimumOutputLimitBytes &&
		limits.OutputBytes <= problemcontract.MaximumOutputLimitBytes &&
		limits.ProcessCount >= problemcontract.MinimumProcessLimit &&
		limits.ProcessCount <= problemcontract.MaximumProcessLimit &&
		limits.CompileCPUTimeMilliseconds >= problemcontract.MinimumCPUTimeLimitMilliseconds &&
		limits.CompileCPUTimeMilliseconds <= problemcontract.MaximumWallTimeLimitMilliseconds &&
		limits.CompileWallTimeMilliseconds >= limits.CompileCPUTimeMilliseconds &&
		limits.CompileWallTimeMilliseconds <= problemcontract.MaximumWallTimeLimitMilliseconds &&
		limits.TotalAttemptWallMilliseconds >= limits.CompileWallTimeMilliseconds &&
		total <= maximumAttemptWallTime
}

func packageCaseMatchesSpec(
	manifest testpackage.Manifest,
	caseData testpackage.Case,
	spec submissionports.RunTestSpec,
) bool {
	if spec.GroupIndex < 0 || spec.GroupIndex >= len(manifest.Groups) {
		return false
	}
	group := manifest.Groups[spec.GroupIndex]
	if spec.OrderIndex < 0 || spec.OrderIndex >= len(group.Cases) {
		return false
	}
	metadata := group.Cases[spec.OrderIndex]
	return metadata.Kind == spec.Kind && caseData.Kind == spec.Kind &&
		group.StopOnFailure == spec.StopOnFailure &&
		metadata.Input.Size == spec.InputBytes &&
		metadata.Expected.Size == spec.OutputBytes &&
		metadata.Input.SHA256 == fmt.Sprintf("%x", spec.InputSHA256[:]) &&
		metadata.Expected.SHA256 == fmt.Sprintf("%x", spec.OutputSHA256[:]) &&
		int64(len(caseData.Input)) == spec.InputBytes &&
		int64(len(caseData.ExpectedOutput)) == spec.OutputBytes &&
		sha256.Sum256(caseData.Input) == spec.InputSHA256 &&
		sha256.Sum256(caseData.ExpectedOutput) == spec.OutputSHA256
}

func buildRunTestResult(
	plan submissionports.RunExecutionPlan,
	test submissionports.RunTestSpec,
	executionOrder int,
	verdict submissionentity.Verdict,
	checked checker.Result,
	result executor.CaseResult,
	startedAt time.Time,
	endedAt time.Time,
) (submissionports.RunTestResult, error) {
	if startedAt.IsZero() || endedAt.Before(startedAt) {
		return submissionports.RunTestResult{}, ErrLeaseExecutorInvalid
	}
	checkerCode := checked.Code
	if checkerCode == "" {
		checkerCode = "not_run"
	}
	metadata, err := json.Marshal(struct {
		CheckerKey     string `json:"checker_key"`
		CheckerVersion string `json:"checker_version"`
		Code           string `json:"code"`
	}{
		CheckerKey:     plan.Checker.Key,
		CheckerVersion: plan.Checker.Version,
		Code:           checkerCode,
	})
	if err != nil {
		return submissionports.RunTestResult{}, err
	}
	exitCode := result.Execution.ExitCode
	return submissionports.RunTestResult{
		RunID:              plan.RunID,
		TestsetRevisionID:  plan.TestsetRevisionID,
		TestcaseRevisionID: test.RevisionID,
		GroupID:            test.GroupID,
		GroupIndex:         test.GroupIndex,
		CaseOrder:          test.OrderIndex,
		ExecutionOrder:     executionOrder,
		Kind:               test.Kind,
		StopOnFailure:      test.StopOnFailure,
		Verdict:            verdict,
		TimeMilliseconds:   boundedMilliseconds(result.Execution.WallTime),
		MemoryKilobytes:    boundedKilobytes(result.Execution.PeakMemoryBytes),
		ExitCode:           &exitCode,
		StdoutBytes:        len(result.Output),
		StderrBytes:        len(result.Execution.Stderr),
		CheckerMetadata:    metadata,
		ExecutionStartedAt: startedAt.UTC(),
		ExecutionEndedAt:   endedAt.UTC(),
	}, nil
}

func executionNeedsChecker(result supervisor.ExecuteResult) bool {
	return !result.OOMKilled &&
		!result.MemoryLimitExceeded &&
		!result.ProcessLimitExceeded &&
		!result.OutputLimitExceeded &&
		!result.CPUTimeLimitExceeded &&
		!result.WallTimeLimitExceeded &&
		result.ExitCode == 0 &&
		result.Signal == ""
}

func aggregateTestResults(
	results []submissionports.RunTestResult,
) (int, *int, *int) {
	if len(results) == 0 {
		return 0, nil, nil
	}
	passed := 0
	maximumTime := 0
	maximumMemory := 0
	for _, result := range results {
		if result.Verdict == submissionentity.VerdictAccepted {
			passed++
		}
		maximumTime = max(maximumTime, result.TimeMilliseconds)
		maximumMemory = max(maximumMemory, result.MemoryKilobytes)
	}
	return passed, &maximumTime, &maximumMemory
}

func safeCompileDiagnostic(
	status executor.CompileStatus,
	value []byte,
	maximumBytes int,
) *string {
	if status == executor.CompileStatusLimitExceeded {
		text := "Compilation exceeded the configured resource limit."
		return &text
	}
	if maximumBytes < 1 || len(value) == 0 {
		return nil
	}
	normalized := strings.ToValidUTF8(string(value), "\uFFFD")
	var result strings.Builder
	result.Grow(min(len(normalized), maximumBytes))
	for _, character := range normalized {
		if character != '\n' && character != '\r' && character != '\t' &&
			(unicode.IsControl(character) || unicode.In(character, unicode.Cf)) {
			character = '\uFFFD'
		}
		length := utf8.RuneLen(character)
		if result.Len()+length > maximumBytes {
			break
		}
		result.WriteRune(character)
	}
	if result.Len() == 0 {
		return nil
	}
	text := result.String()
	return &text
}

func executionIdentity(lease submissionports.RunLease) supervisor.ExecutionIdentity {
	return supervisor.ExecutionIdentity{
		RunID:        lease.Dispatch.RunID,
		AttemptID:    lease.Attempt.ID,
		WorkerBootID: lease.Attempt.WorkerBootID,
	}
}

func digestText(value [32]byte) string {
	return fmt.Sprintf("sha256:%x", value[:])
}

func phaseTransitionIncident(phase string) submissionports.InfrastructureIncident {
	return submissionports.InfrastructureIncident{
		Classification: "infrastructure",
		Code:           "phase_" + phase + "_failed",
		Summary:        "the durable judge phase transition did not commit",
	}
}

func boundedMilliseconds(value time.Duration) int {
	if value <= 0 {
		return 0
	}
	return int(value / time.Millisecond)
}

func boundedKilobytes(value int64) int {
	if value <= 0 {
		return 0
	}
	return int((value + 1023) >> 10)
}

func maxInt64(left int64, right int64) int64 {
	if left > right {
		return left
	}
	return right
}

func clearJudgeCasePayload(payload *submissionports.JudgeCasePayload) {
	if payload == nil {
		return
	}
	clear(payload.Input.Content)
	clear(payload.Expected.Content)
	payload.Input.Content = nil
	payload.Expected.Content = nil
}

func clearCaseResult(result *executor.CaseResult) {
	if result == nil {
		return
	}
	clear(result.Output)
	clear(result.Execution.Stdout)
	clear(result.Execution.Stderr)
	clear(result.Execution.OutputArchive)
	result.Output = nil
	result.Execution.Stdout = nil
	result.Execution.Stderr = nil
	result.Execution.OutputArchive = nil
}

func clearCompileOutcome(outcome *executor.CompileOutcome) {
	if outcome == nil {
		return
	}
	clear(outcome.Diagnostic)
	clear(outcome.Execution.Stdout)
	clear(outcome.Execution.Stderr)
	clear(outcome.Execution.OutputArchive)
	outcome.Diagnostic = nil
	outcome.Execution.Stdout = nil
	outcome.Execution.Stderr = nil
	outcome.Execution.OutputArchive = nil
}

func validateCompileOutcome(
	outcome executor.CompileOutcome,
	lease submissionports.RunLease,
	profile problementity.RuntimeProfile,
) (submissionports.InfrastructureIncident, error) {
	evidenceIncident := submissionports.InfrastructureIncident{
		Classification: "integrity",
		Code:           "compile_evidence_invalid",
		Summary:        "sandbox compilation evidence failed trusted validation",
	}
	if !validTrustedExecution(outcome.Execution) {
		return evidenceIncident, ErrUntrustedExecution
	}

	limitExceeded := outcome.Execution.OOMKilled ||
		outcome.Execution.MemoryLimitExceeded ||
		outcome.Execution.ProcessLimitExceeded ||
		outcome.Execution.OutputLimitExceeded ||
		outcome.Execution.CPUTimeLimitExceeded ||
		outcome.Execution.WallTimeLimitExceeded
	switch outcome.Status {
	case executor.CompileStatusRejected:
		if outcome.Artifact != nil || limitExceeded ||
			(outcome.Execution.ExitCode == 0 && outcome.Execution.Signal == "") {
			return evidenceIncident, ErrUntrustedExecution
		}
	case executor.CompileStatusLimitExceeded:
		if outcome.Artifact != nil || !limitExceeded {
			return evidenceIncident, ErrUntrustedExecution
		}
	case executor.CompileStatusSucceeded:
		if outcome.Execution.ExitCode != 0 || outcome.Execution.Signal != "" ||
			limitExceeded || len(outcome.Execution.OutputArchive) != 0 {
			return evidenceIncident, ErrUntrustedExecution
		}
		if outcome.Artifact == nil {
			return submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "compiled_artifact_missing",
				Summary:        "successful compilation produced no staged artifact",
			}, executor.ErrCompileInfrastructure
		}
		if outcome.Artifact.AttemptID != lease.Attempt.ID ||
			outcome.Artifact.ManifestChecksum != profile.ManifestChecksum ||
			outcome.Artifact.RuntimeProfile.ManifestChecksum != profile.ManifestChecksum ||
			!reflect.DeepEqual(outcome.Artifact.RuntimeProfile, profile) {
			return submissionports.InfrastructureIncident{
				Classification: "integrity",
				Code:           "compiled_artifact_mismatch",
				Summary:        "compiled artifact escaped its exact lease and runtime contract",
			}, executor.ErrInvalidArtifact
		}
	default:
		return submissionports.InfrastructureIncident{
			Classification: "integrity",
			Code:           "compile_status_invalid",
			Summary:        "the compiler returned an unknown status",
		}, ErrLeaseExecutorInvalid
	}
	return submissionports.InfrastructureIncident{}, nil
}

func nilLeaseExecutionDependency(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map,
		reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}

var _ DurableLeaseExecutor = (*LeaseExecutor)(nil)
var _ CompiledArtifactReleaser = StagedArtifactReleaser{}
