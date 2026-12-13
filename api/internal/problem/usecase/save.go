package usecase

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/text/unicode/norm"

	"github.com/huynhanx03/judgify/internal/platform/correlation"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
	"github.com/huynhanx03/judgify/internal/problem/testpackage"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const problemVersionSavedEventV1 = problemcontract.EventVersionSavedV1

type ProblemSaveDependencies struct {
	Transactions platformtx.UnitOfWork
	Repository   ports.ProblemSaveRepository
	TestPackages ports.TestPackageStore
	Authorizer   ports.ProblemSaveAuthorizer
	Catalog      ports.AuthoringCatalogFence
	Runtimes     ports.ExecutionCatalog
	Checkers     ports.CheckerCatalog
	Taxonomy     ports.TaxonomyCatalog
	Renderer     ports.ProblemSaveRenderer
	Content      contentrender.Repository
	Audit        audit.Appender
	Outbox       eventing.OutboxAppender
}

type ProblemSaveOption func(*problemSaveService) error

func WithProblemSaveClock(clock func() time.Time) ProblemSaveOption {
	return func(service *problemSaveService) error {
		if clock == nil {
			return ports.ErrInvalidProblemSave
		}
		service.clock = clock
		return nil
	}
}

func WithProblemSaveIDGenerator(generator func() uuid.UUID) ProblemSaveOption {
	return func(service *problemSaveService) error {
		if generator == nil {
			return ports.ErrInvalidProblemSave
		}
		service.newID = generator
		return nil
	}
}

type problemSaveService struct {
	dependencies ProblemSaveDependencies
	clock        func() time.Time
	newID        func() uuid.UUID
}

func NewProblemSaveService(
	dependencies ProblemSaveDependencies,
	options ...ProblemSaveOption,
) (ports.ProblemSaveService, error) {
	if invalidProblemSaveDependencies(dependencies) {
		return nil, ports.ErrInvalidProblemSave
	}
	service := &problemSaveService{
		dependencies: dependencies,
		clock:        func() time.Time { return time.Now().UTC() },
		newID:        uuid.New,
	}
	for _, option := range options {
		if option == nil {
			return nil, ports.ErrInvalidProblemSave
		}
		if err := option(service); err != nil {
			return nil, err
		}
	}
	return service, nil
}

var _ ports.ProblemSaveService = (*problemSaveService)(nil)

type problemVersionSavedEventPayload struct {
	ProblemID              string `json:"problem_id"`
	ProblemVersionID       string `json:"problem_version_id"`
	TestsetRevisionID      string `json:"testset_revision_id"`
	RenderSourceID         string `json:"render_source_id"`
	RenderArtifactID       string `json:"render_artifact_id"`
	ArtifactStatus         string `json:"artifact_status"`
	ContentChecksum        string `json:"content_checksum"`
	TestsetChecksum        string `json:"testset_checksum"`
	RewardSnapshotChecksum string `json:"reward_snapshot_checksum"`
	TestCount              int    `json:"test_count"`
	Status                 int    `json:"status"`
	Version                int64  `json:"version"`
}

type preparedSave struct {
	title            string
	statement        contentrender.NormalizedSource
	reward           ports.RewardIntent
	checker          json.RawMessage
	runtimeKeys      []string
	problemVersionID uuid.UUID
	testsetID        uuid.UUID
	source           contentrender.Source
	artifact         contentrender.Artifact
	groups           []testcaseGroupBlueprint
	assets           []entity.TestAsset
	packageChecksum  [32]byte
	savedAt          time.Time
	reason           string
}

type testcaseGroupBlueprint struct {
	id            uuid.UUID
	stopOnFailure bool
	cases         []testcaseBlueprint
}

type testcaseBlueprint struct {
	id               uuid.UUID
	testCaseID       uuid.UUID
	kind             string
	inputChecksum    [32]byte
	expectedChecksum [32]byte
}

func (service *problemSaveService) Save(
	ctx context.Context,
	command ports.SaveProblemCommand,
) (ports.ProblemSaveResult, error) {
	if service == nil || invalidProblemSaveDependencies(service.dependencies) ||
		service.clock == nil || service.newID == nil || ctx == nil {
		return ports.ProblemSaveResult{}, ports.ErrInvalidProblemSave
	}
	if err := ctx.Err(); err != nil {
		return ports.ProblemSaveResult{}, err
	}
	actorUserID, actorSessionID, err := problemSaveActor(ctx)
	if err != nil {
		return ports.ProblemSaveResult{}, err
	}
	ctx = correlation.EnsureContext(ctx)
	prepared, err := service.prepare(ctx, command, actorUserID)
	if err != nil {
		return ports.ProblemSaveResult{}, err
	}
	prepared.packageChecksum, err = service.uploadTestPackage(ctx, command.Groups)
	if err != nil {
		return ports.ProblemSaveResult{}, fmt.Errorf("store immutable testcase package: %w", err)
	}

	logger.FromContext(ctx).Debug(
		"problem version save started",
		zap.String("problem_id", command.ProblemID.String()),
		zap.String("catalog_version", command.CatalogVersion),
		zap.Int64("expected_version", command.ExpectedVersion),
		zap.Int("test_count", testcaseCount(command.Groups)),
	)

	var result ports.ProblemSaveResult
	transactionErr := service.dependencies.Transactions.Within(ctx, func(txCtx context.Context) error {
		aggregate, err := service.dependencies.Repository.LockAggregate(txCtx, command.ProblemID)
		if err != nil {
			return fmt.Errorf("lock problem aggregate: %w", err)
		}
		if err := aggregate.Validate(); err != nil {
			return err
		}
		if aggregate.Version != command.ExpectedVersion {
			return ports.ErrProblemSaveConflict
		}
		if aggregate.Status == problemcontract.StatusArchived && aggregate.Current != nil {
			return entity.ErrProblemArchived
		}
		if err := service.dependencies.Authorizer.AuthorizeProblemSave(txCtx, aggregate); err != nil {
			return errors.Join(ports.ErrProblemSaveDenied, err)
		}
		if err := service.dependencies.Catalog.ValidateAuthoringCatalogVersion(
			txCtx,
			command.CatalogVersion,
		); err != nil {
			return fmt.Errorf("validate authoring catalog version: %w", err)
		}
		if err := service.dependencies.Runtimes.ValidateRuntimeKeys(txCtx, prepared.runtimeKeys); err != nil {
			return fmt.Errorf("validate problem runtimes: %w", err)
		}
		if err := service.dependencies.Checkers.ValidateChecker(
			txCtx,
			command.CheckerKey,
			command.CheckerVersion,
			append(json.RawMessage(nil), prepared.checker...),
		); err != nil {
			return fmt.Errorf("validate problem checker: %w", err)
		}
		if err := service.dependencies.Runtimes.ValidateExecutionPairings(
			txCtx,
			prepared.runtimeKeys,
			command.CheckerKey,
			command.CheckerVersion,
		); err != nil {
			return fmt.Errorf("validate problem execution capabilities: %w", err)
		}

		numbers, err := service.dependencies.Repository.NextVersionNumbers(txCtx, aggregate.ID)
		if err != nil {
			return fmt.Errorf("allocate problem version numbers: %w", err)
		}
		if !validSaveVersionNumbers(numbers) {
			return ports.ErrInvalidProblemSave
		}
		facts, err := service.dependencies.Taxonomy.ResolveRewardFacts(txCtx, prepared.reward)
		if err != nil {
			return fmt.Errorf("resolve problem taxonomy facts: %w", err)
		}
		reward, err := entity.BuildRewardSnapshot(facts)
		if err != nil {
			return fmt.Errorf("build problem reward snapshot: %w", err)
		}
		assetsByChecksum := make(map[[32]byte]entity.TestAsset, len(prepared.assets))
		for _, asset := range prepared.assets {
			assetsByChecksum[asset.SHA256] = cloneTestAssetValue(asset)
		}
		testset, err := buildTestset(
			txCtx,
			prepared,
			aggregate.ID,
			actorUserID,
			numbers.TestsetRevision,
			assetsByChecksum,
			prepared.packageChecksum,
		)
		if err != nil {
			return err
		}
		source, err := service.dependencies.Content.RegisterSource(txCtx, prepared.source)
		if err != nil {
			return fmt.Errorf("register problem render source: %w", err)
		}
		if !sameSource(source, prepared.source) {
			return contentrender.ErrCorruptPersistence
		}
		artifact, err := service.dependencies.Content.StoreArtifact(
			txCtx,
			source,
			prepared.artifact,
		)
		if err != nil {
			return fmt.Errorf("store immutable render artifact: %w", err)
		}
		if !sameStoredArtifact(artifact, prepared.artifact) || artifact.ID == uuid.Nil {
			return contentrender.ErrCorruptPersistence
		}
		if err := artifact.ValidateFor(source); err != nil {
			return err
		}
		prepared.artifact = artifact
		version, err := buildProblemVersion(
			prepared,
			command,
			reward,
			aggregate.ID,
			actorUserID,
			numbers.Version,
			testset,
		)
		if err != nil {
			return err
		}
		if err := service.dependencies.Repository.StoreProblemVersion(txCtx, version); err != nil {
			return fmt.Errorf("store immutable problem version: %w", err)
		}
		selection := entity.RenderSelection{
			ProblemVersionID: version.ID,
			SourceID:         source.ID,
			SourceKind:       string(source.Kind),
			SourceChecksum:   source.Checksum,
			ArtifactID:       artifact.ID,
		}
		if err := selection.Validate(); err != nil {
			return err
		}
		updated, err := service.dependencies.Repository.AdvanceVersion(
			txCtx,
			aggregate.ID,
			command.ExpectedVersion,
			selection,
			prepared.savedAt,
		)
		if err != nil {
			return fmt.Errorf("advance current problem version: %w", err)
		}
		if err := validateVersionAdvance(updated, aggregate, selection, prepared.savedAt); err != nil {
			return err
		}

		eventID, err := service.identifier()
		if err != nil {
			return err
		}
		payload := problemVersionSavedEventPayload{
			ProblemID:              aggregate.ID.String(),
			ProblemVersionID:       version.ID.String(),
			TestsetRevisionID:      testset.ID.String(),
			RenderSourceID:         source.ID.String(),
			RenderArtifactID:       artifact.ID.String(),
			ArtifactStatus:         artifact.Status,
			ContentChecksum:        hex.EncodeToString(version.ContentChecksum[:]),
			TestsetChecksum:        hex.EncodeToString(testset.PackageChecksum[:]),
			RewardSnapshotChecksum: hex.EncodeToString(version.Reward.Checksum[:]),
			TestCount:              testset.TestCount,
			Status:                 updated.Status,
			Version:                updated.Version,
		}
		payloadJSON, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("encode problem version event: %w", err)
		}
		if _, err := service.dependencies.Audit.Append(txCtx, audit.Entry{
			ID:             eventID,
			ActorUserID:    &actorUserID,
			ActorSessionID: &actorSessionID,
			Action:         problemVersionSavedEventV1,
			Resource:       problemAggregateType,
			ResourceID:     aggregate.ID.String(),
			Reason:         prepared.reason,
			Before: map[string]any{
				"status":  aggregate.Status,
				"version": aggregate.Version,
			},
			After: map[string]any{
				"status":              updated.Status,
				"version":             updated.Version,
				"problem_version_id":  version.ID.String(),
				"testset_revision_id": testset.ID.String(),
				"render_source_id":    source.ID.String(),
				"render_artifact_id":  artifact.ID.String(),
				"render_status":       artifact.Status,
				"test_count":          testset.TestCount,
			},
			CorrelationID: correlation.FromContext(txCtx),
			OccurredAt:    prepared.savedAt,
		}); err != nil {
			return fmt.Errorf("append problem version audit: %w", err)
		}
		if err := service.dependencies.Outbox.Append(txCtx, eventing.Event{
			ID:               eventID,
			Type:             problemVersionSavedEventV1,
			AggregateType:    problemAggregateType,
			AggregateID:      aggregate.ID,
			AggregateVersion: updated.Version,
			CorrelationID:    correlation.FromContext(txCtx),
			Payload:          payloadJSON,
			OccurredAt:       prepared.savedAt,
		}); err != nil {
			return fmt.Errorf("append problem version event: %w", err)
		}
		result = ports.ProblemSaveResult{
			ProblemID:         aggregate.ID,
			ProblemVersionID:  version.ID,
			TestsetRevisionID: testset.ID,
			RenderSourceID:    source.ID,
			RenderArtifactID:  artifact.ID,
			ArtifactStatus:    artifact.Status,
			Diagnostics:       cloneDiagnostics(artifact.Diagnostics),
			Version:           updated.Version,
			Status:            updated.Status,
			SavedAt:           prepared.savedAt,
		}
		return nil
	})
	if transactionErr != nil {
		logger.FromContext(ctx).Debug(
			"problem version save rejected",
			zap.String("problem_id", command.ProblemID.String()),
			zap.Int64("expected_version", command.ExpectedVersion),
			zap.Error(transactionErr),
		)
		return ports.ProblemSaveResult{}, transactionErr
	}
	logger.FromContext(ctx).Info(
		"problem version saved",
		zap.String("problem_id", result.ProblemID.String()),
		zap.String("problem_version_id", result.ProblemVersionID.String()),
		zap.String("testset_revision_id", result.TestsetRevisionID.String()),
		zap.String("render_status", result.ArtifactStatus),
		zap.Int64("version", result.Version),
	)
	return result, nil
}

func (service *problemSaveService) uploadTestPackage(
	ctx context.Context,
	groups []ports.ProblemSaveTestcaseGroup,
) ([32]byte, error) {
	tenantID, err := tenantctx.RequireTenant(ctx)
	if err != nil {
		return [32]byte{}, err
	}
	packageGroups := make([]testpackage.Group, len(groups))
	for groupIndex, group := range groups {
		packageGroups[groupIndex] = testpackage.Group{
			StopOnFailure: group.StopOnFailure,
			Cases:         make([]testpackage.Case, len(group.Cases)),
		}
		for caseIndex, testcase := range group.Cases {
			packageGroups[groupIndex].Cases[caseIndex] = testpackage.Case{
				Kind: testcase.Kind, Input: testcase.Input,
				ExpectedOutput: testcase.ExpectedOutput,
			}
		}
	}
	temporary, err := os.CreateTemp("", "judgify-test-package-*.zip")
	if err != nil {
		return [32]byte{}, fmt.Errorf("create testcase package: %w", err)
	}
	path := temporary.Name()
	defer func() { _ = os.Remove(path) }()
	checksum, _, err := testpackage.Write(packageGroups, temporary)
	if err != nil {
		_ = temporary.Close()
		return [32]byte{}, err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return [32]byte{}, fmt.Errorf("sync testcase package: %w", err)
	}
	info, err := temporary.Stat()
	if err != nil {
		_ = temporary.Close()
		return [32]byte{}, fmt.Errorf("stat testcase package: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return [32]byte{}, fmt.Errorf("close testcase package: %w", err)
	}
	content, err := os.Open(path)
	if err != nil {
		return [32]byte{}, fmt.Errorf("open testcase package: %w", err)
	}
	defer func() { _ = content.Close() }()
	if err := service.dependencies.TestPackages.Put(ctx, tenantID, checksum, content, info.Size()); err != nil {
		return [32]byte{}, err
	}
	return checksum, nil
}

func (service *problemSaveService) prepare(
	ctx context.Context,
	command ports.SaveProblemCommand,
	actorUserID uuid.UUID,
) (preparedSave, error) {
	if command.ProblemID == uuid.Nil || command.ExpectedVersion < 1 ||
		!ports.IsAuthoringCatalogVersion(command.CatalogVersion) {
		return preparedSave{}, ports.ErrInvalidProblemSave
	}
	reason, err := normalizeSaveReason(command.Reason)
	if err != nil {
		return preparedSave{}, err
	}
	title := norm.NFC.String(strings.TrimSpace(command.Title))
	if title == "" || !utf8.ValidString(title) || strings.IndexByte(title, 0) >= 0 ||
		len(title) > problemcontract.MaximumTitleBytes {
		return preparedSave{}, ports.ErrInvalidProblemSave
	}
	statement, err := contentrender.NormalizeMarkdown(command.StatementMarkdown)
	if err != nil || len(statement.Bytes) == 0 ||
		len(statement.Bytes) > problemcontract.MaximumStatementMarkdownBytes ||
		strings.TrimSpace(string(statement.Bytes)) == "" {
		return preparedSave{}, errors.Join(ports.ErrInvalidProblemSave, err)
	}
	reward, err := canonicalRewardIntent(command.Reward)
	if err != nil {
		return preparedSave{}, errors.Join(ports.ErrInvalidProblemSave, err)
	}
	if err := command.Limits.Validate(); err != nil {
		return preparedSave{}, errors.Join(ports.ErrInvalidProblemSave, err)
	}
	checker, err := entity.CanonicalizeCheckerConfig(command.CheckerConfig)
	if err != nil {
		return preparedSave{}, errors.Join(ports.ErrInvalidProblemSave, err)
	}
	runtimeKeys := append([]string(nil), command.AllowedRuntimeKeys...)
	slices.Sort(runtimeKeys)
	if !validSaveProtocolIdentifier(command.CheckerKey, problemcontract.MaximumCheckerKeyBytes) ||
		!validSaveProtocolIdentifier(
			command.CheckerVersion,
			problemcontract.MaximumCheckerVersionBytes,
		) ||
		!validRuntimeKeys(runtimeKeys) {
		return preparedSave{}, ports.ErrInvalidProblemSave
	}
	savedAt, err := service.timestamp()
	if err != nil {
		return preparedSave{}, err
	}
	problemVersionID, err := service.identifier()
	if err != nil {
		return preparedSave{}, err
	}
	testsetID, err := service.identifier()
	if err != nil {
		return preparedSave{}, err
	}
	sourceID, err := service.identifier()
	if err != nil {
		return preparedSave{}, err
	}
	groups, assets, err := service.prepareTestcases(
		command.Groups,
		savedAt,
	)
	if err != nil {
		return preparedSave{}, err
	}
	source := contentrender.Source{
		ID:              sourceID,
		OwnerContentID: problemVersionID,
		Kind:            contentrender.ProblemStatement,
		Checksum:        statement.Checksum,
		CreatedBy:       cloneUUID(&actorUserID),
		CreatedAt:       savedAt,
	}
	if err := source.Validate(); err != nil {
		return preparedSave{}, errors.Join(ports.ErrInvalidProblemSave, err)
	}
	prepared := preparedSave{
		title: title, statement: statement, reward: reward, checker: checker,
		runtimeKeys: runtimeKeys, problemVersionID: problemVersionID, testsetID: testsetID,
		source: source, groups: groups, assets: assets, savedAt: savedAt,
		reason: reason,
	}
	artifact, err := service.dependencies.Renderer.Render(ctx, contentrender.RenderRequest{
		SourceID:           source.ID,
		SourceKind:         source.Kind,
		SourceChecksum:     source.Checksum,
		NormalizedMarkdown: append([]byte(nil), statement.Bytes...),
	})
	if err != nil {
		return preparedSave{}, fmt.Errorf("render problem save: %w", err)
	}
	artifact.CreatedBy = cloneUUID(&actorUserID)
	artifact.CreatedAt = savedAt
	if err := artifact.ValidateFor(source); err != nil {
		return preparedSave{}, errors.Join(ports.ErrInvalidProblemSave, err)
	}
	prepared.artifact = artifact
	return prepared, nil
}

func (service *problemSaveService) prepareTestcases(
	groups []ports.ProblemSaveTestcaseGroup,
	savedAt time.Time,
) ([]testcaseGroupBlueprint, []entity.TestAsset, error) {
	if len(groups) == 0 || len(groups) > problemcontract.MaximumTestcaseGroups {
		return nil, nil, ports.ErrInvalidProblemSave
	}
	preparedGroups := make([]testcaseGroupBlueprint, len(groups))
	assets := make([]entity.TestAsset, 0)
	assetIndex := make(map[[32]byte]int)
	testCaseIDs := make(map[uuid.UUID]struct{})
	testCount := 0
	hiddenCount := 0
	var totalBytes int64
	for groupIndex, group := range groups {
		if len(group.Cases) == 0 {
			return nil, nil, ports.ErrInvalidProblemSave
		}
		groupID, err := service.identifier()
		if err != nil {
			return nil, nil, err
		}
		preparedGroups[groupIndex] = testcaseGroupBlueprint{
			id: groupID, stopOnFailure: group.StopOnFailure,
			cases: make([]testcaseBlueprint, len(group.Cases)),
		}
		for caseIndex, testcase := range group.Cases {
			testCount++
			if testCount > problemcontract.MaximumTestCases ||
				!problemcontract.IsTestKind(testcase.Kind) {
				return nil, nil, ports.ErrInvalidProblemSave
			}
			if testcase.Kind == problemcontract.TestKindHidden {
				hiddenCount++
			}
			testCaseID := uuid.Nil
			if testcase.TestCaseID != nil {
				testCaseID = *testcase.TestCaseID
			}
			if testCaseID == uuid.Nil {
				testCaseID, err = service.identifier()
				if err != nil {
					return nil, nil, err
				}
			}
			if _, duplicate := testCaseIDs[testCaseID]; duplicate {
				return nil, nil, ports.ErrInvalidProblemSave
			}
			testCaseIDs[testCaseID] = struct{}{}
			caseRevisionID, err := service.identifier()
			if err != nil {
				return nil, nil, err
			}
			inputChecksum, err := service.prepareAsset(
				testcase.Input,
				savedAt,
				assetIndex,
				&assets,
			)
			if err != nil {
				return nil, nil, err
			}
			expectedChecksum, err := service.prepareAsset(
				testcase.ExpectedOutput,
				savedAt,
				assetIndex,
				&assets,
			)
			if err != nil {
				return nil, nil, err
			}
			totalBytes += int64(len(testcase.Input)) + int64(len(testcase.ExpectedOutput))
			if totalBytes > problemcontract.MaximumTestsetUncompressedBytes {
				return nil, nil, ports.ErrInvalidProblemSave
			}
			preparedGroups[groupIndex].cases[caseIndex] = testcaseBlueprint{
				id: caseRevisionID, testCaseID: testCaseID, kind: testcase.Kind,
				inputChecksum: inputChecksum, expectedChecksum: expectedChecksum,
			}
		}
	}
	if hiddenCount == 0 {
		return nil, nil, errors.Join(ports.ErrInvalidProblemSave, entity.ErrHiddenTestRequired)
	}
	return preparedGroups, assets, nil
}

func (service *problemSaveService) prepareAsset(
	content []byte,
	savedAt time.Time,
	assetIndex map[[32]byte]int,
	assets *[]entity.TestAsset,
) ([32]byte, error) {
	if len(content) > problemcontract.MaximumTestAssetBytes {
		return [32]byte{}, ports.ErrInvalidProblemSave
	}
	owned := append([]byte(nil), content...)
	checksum := sha256.Sum256(owned)
	if index, exists := assetIndex[checksum]; exists {
		if !bytes.Equal((*assets)[index].Content, owned) {
			return [32]byte{}, entity.ErrTestAssetIntegrity
		}
		return checksum, nil
	}
	id, err := service.identifier()
	if err != nil {
		return [32]byte{}, err
	}
	asset := entity.TestAsset{
		ID: id, SHA256: checksum, Encoding: problemcontract.AssetEncodingIdentity,
		Content: owned, UncompressedSize: int64(len(owned)), CreatedAt: savedAt,
	}
	if err := asset.ValidateMetadata(); err != nil {
		return [32]byte{}, errors.Join(ports.ErrInvalidProblemSave, err)
	}
	assetIndex[checksum] = len(*assets)
	*assets = append(*assets, asset)
	return checksum, nil
}

func buildTestset(
	ctx context.Context,
	prepared preparedSave,
	problemID uuid.UUID,
	actorUserID uuid.UUID,
	versionNumber int64,
	assets map[[32]byte]entity.TestAsset,
	packageChecksum [32]byte,
) (entity.TestsetRevision, error) {
	if ctx == nil {
		return entity.TestsetRevision{}, ports.ErrInvalidProblemSave
	}
	if err := ctx.Err(); err != nil {
		return entity.TestsetRevision{}, err
	}
	testset := entity.TestsetRevision{
		ID: prepared.testsetID, ProblemID: problemID, Version: versionNumber,
		PackageChecksum: packageChecksum,
		CreatedBy:       actorUserID, CreatedAt: prepared.savedAt,
		Groups: make([]entity.TestcaseGroup, len(prepared.groups)),
	}
	for groupIndex, group := range prepared.groups {
		if err := ctx.Err(); err != nil {
			return entity.TestsetRevision{}, err
		}
		testset.Groups[groupIndex] = entity.TestcaseGroup{
			ID: group.id, TestsetRevisionID: testset.ID, GroupIndex: groupIndex,
			StopOnFailure: group.stopOnFailure, CreatedAt: prepared.savedAt,
			Cases: make([]entity.TestcaseRevision, len(group.cases)),
		}
		for caseIndex, testcase := range group.cases {
			if err := ctx.Err(); err != nil {
				return entity.TestsetRevision{}, err
			}
			input, inputOK := assets[testcase.inputChecksum]
			expected, expectedOK := assets[testcase.expectedChecksum]
			if !inputOK || !expectedOK {
				return entity.TestsetRevision{}, entity.ErrTestAssetIntegrity
			}
			testset.Groups[groupIndex].Cases[caseIndex] = entity.TestcaseRevision{
				ID: testcase.id, TestCaseID: testcase.testCaseID,
				TestsetRevisionID: testset.ID, ProblemID: problemID,
				Kind: testcase.kind, GroupIndex: groupIndex, OrderIndex: caseIndex,
				InputAsset: input, ExpectedAsset: expected, Weight: 1,
				StopOnFailure: group.stopOnFailure, CreatedAt: prepared.savedAt,
			}
			testset.TestCount++
			testset.TotalUncompressedBytes +=
				input.UncompressedSize + expected.UncompressedSize
		}
	}
	if err := testset.ValidateStructure(); err != nil {
		return entity.TestsetRevision{}, err
	}
	if err := testset.VerifyAssets(ctx, entity.IdentityAssetVerifier{}); err != nil {
		return entity.TestsetRevision{}, err
	}
	return testset, nil
}

func buildProblemVersion(
	prepared preparedSave,
	command ports.SaveProblemCommand,
	reward entity.RewardSnapshot,
	problemID uuid.UUID,
	actorUserID uuid.UUID,
	versionNumber int64,
	testset entity.TestsetRevision,
) (entity.ProblemVersion, error) {
	version := entity.ProblemVersion{
		ID: prepared.problemVersionID, ProblemID: problemID, Version: versionNumber,
		Status: problemcontract.StatusPublished,
		Title:  prepared.title, StatementMarkdown: append([]byte(nil), prepared.statement.Bytes...),
		RenderOwnerProblemVersionID: prepared.problemVersionID,
		RenderSourceID:              prepared.source.ID, RenderSourceKind: string(prepared.source.Kind),
		RenderSourceChecksum: prepared.source.Checksum, Reward: cloneReward(reward),
		RenderArtifactID: prepared.artifact.ID,
		RewardChecksum:   reward.Checksum,
		Limits:           command.Limits, CheckerKey: command.CheckerKey,
		CheckerVersion:      command.CheckerVersion,
		CheckerConfig:       append(json.RawMessage(nil), prepared.checker...),
		TestsetRevisionID:   testset.ID,
		TestPackageChecksum: testset.PackageChecksum,
		TestCount:           testset.TestCount,
		AllowedRuntimeKeys:  append([]string(nil), prepared.runtimeKeys...),
		CreatedBy:           actorUserID, CreatedAt: prepared.savedAt,
	}
	checksum, err := version.ComputeContentChecksum()
	if err != nil {
		return entity.ProblemVersion{}, err
	}
	version.ContentChecksum = checksum
	if err := version.Validate(); err != nil {
		return entity.ProblemVersion{}, err
	}
	return version, nil
}

func canonicalRewardIntent(value ports.RewardIntent) (ports.RewardIntent, error) {
	if value.DifficultyID == uuid.Nil || len(value.TagIDs) > problemcontract.MaximumTags {
		return ports.RewardIntent{}, ports.ErrInvalidProblemSave
	}
	tagIDs := append([]uuid.UUID(nil), value.TagIDs...)
	sort.Slice(tagIDs, func(first, second int) bool {
		return bytes.Compare(tagIDs[first][:], tagIDs[second][:]) < 0
	})
	result := ports.RewardIntent{
		DifficultyID: value.DifficultyID,
		TagIDs:       tagIDs[:0],
	}
	for _, tagID := range tagIDs {
		if tagID == uuid.Nil {
			return ports.RewardIntent{}, ports.ErrInvalidProblemSave
		}
		if len(result.TagIDs) == 0 || result.TagIDs[len(result.TagIDs)-1] != tagID {
			result.TagIDs = append(result.TagIDs, tagID)
		}
	}
	return result, nil
}

func validRuntimeKeys(values []string) bool {
	if len(values) == 0 || len(values) > problemcontract.MaximumAllowedRuntimes {
		return false
	}
	for index, value := range values {
		if !validSaveProtocolIdentifier(value, problemcontract.MaximumRuntimeKeyBytes) ||
			(index > 0 && values[index-1] == value) {
			return false
		}
	}
	return true
}

func validSaveProtocolIdentifier(value string, maximumBytes int) bool {
	if len(value) == 0 || len(value) > maximumBytes {
		return false
	}
	for index := range len(value) {
		character := value[index]
		if (character >= 'a' && character <= 'z') ||
			(character >= '0' && character <= '9') ||
			(index > 0 && (character == '.' || character == '_' || character == '-')) {
			continue
		}
		return false
	}
	return true
}

func validateResolvedAssets(
	candidates []entity.TestAsset,
	resolved []entity.TestAsset,
) (map[[32]byte]entity.TestAsset, error) {
	if len(resolved) != len(candidates) {
		return nil, entity.ErrTestAssetIntegrity
	}
	expected := make(map[[32]byte]entity.TestAsset, len(candidates))
	for _, candidate := range candidates {
		expected[candidate.SHA256] = candidate
	}
	result := make(map[[32]byte]entity.TestAsset, len(resolved))
	for _, asset := range resolved {
		candidate, exists := expected[asset.SHA256]
		if !exists || asset.ID == uuid.Nil ||
			asset.Encoding != candidate.Encoding ||
			asset.UncompressedSize != candidate.UncompressedSize ||
			!bytes.Equal(asset.Content, candidate.Content) {
			return nil, entity.ErrTestAssetIntegrity
		}
		if err := asset.ValidateMetadata(); err != nil {
			return nil, err
		}
		if _, duplicate := result[asset.SHA256]; duplicate {
			return nil, entity.ErrTestAssetIntegrity
		}
		result[asset.SHA256] = cloneTestAssetValue(asset)
	}
	return result, nil
}

func validateVersionAdvance(
	current entity.ProblemAggregate,
	previous entity.ProblemAggregate,
	selection entity.RenderSelection,
	savedAt time.Time,
) error {
	initialSave := previous.Status == problemcontract.StatusArchived && previous.Current == nil
	if !sameStableProblemAggregate(current, previous) ||
		current.Version != previous.Version+1 ||
		current.Current == nil || *current.Current != selection ||
		!current.UpdatedAt.Equal(savedAt) {
		return entity.ErrInvalidProblemAggregate
	}
	if initialSave {
		if current.Status != problemcontract.StatusPublished {
			return entity.ErrInvalidProblemAggregate
		}
	} else if current.Status != previous.Status {
		return entity.ErrInvalidProblemAggregate
	}
	return current.Validate()
}

func validSaveVersionNumbers(value ports.SaveVersionNumbers) bool {
	return value.Version >= 1 &&
		value.Version <= problemcontract.MaximumProblemVersionNumber &&
		value.TestsetRevision >= 1 &&
		value.TestsetRevision <= problemcontract.MaximumTestsetRevisionNumber
}

func sameSource(first, second contentrender.Source) bool {
	return first.ID == second.ID &&
		first.OwnerContentID == second.OwnerContentID &&
		first.Kind == second.Kind &&
		first.Checksum == second.Checksum &&
		sameUUIDPointer(first.CreatedBy, second.CreatedBy) &&
		first.CreatedAt.Equal(second.CreatedAt)
}

func sameStoredArtifact(first, second contentrender.Artifact) bool {
	return first.RendererVersion == second.RendererVersion &&
		first.SanitizerPolicyVersion == second.SanitizerPolicyVersion &&
		first.SanitizedHTML == second.SanitizedHTML &&
		first.ArtifactChecksum == second.ArtifactChecksum &&
		first.Status == second.Status &&
		reflect.DeepEqual(first.Diagnostics, second.Diagnostics) &&
		sameUUIDPointer(first.CreatedBy, second.CreatedBy) &&
		first.CreatedAt.Equal(second.CreatedAt)
}

func sameUUIDPointer(first, second *uuid.UUID) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}

func cloneReward(value entity.RewardSnapshot) entity.RewardSnapshot {
	result := value
	result.Tags.Items = append([]entity.TagSnapshotItem(nil), value.Tags.Items...)
	if value.Elements != nil {
		elements := *value.Elements
		elements.Items = append([]entity.ElementSnapshotItem(nil), value.Elements.Items...)
		result.Elements = &elements
	}
	return result
}

func cloneTestAssets(values []entity.TestAsset) []entity.TestAsset {
	result := make([]entity.TestAsset, len(values))
	for index := range values {
		result[index] = cloneTestAssetValue(values[index])
	}
	return result
}

func cloneTestAssetValue(value entity.TestAsset) entity.TestAsset {
	result := value
	result.Content = append([]byte(nil), value.Content...)
	return result
}

func cloneDiagnostics(values []contentrender.Diagnostic) []contentrender.Diagnostic {
	if values == nil {
		return nil
	}
	result := make([]contentrender.Diagnostic, len(values))
	copy(result, values)
	return result
}

func cloneUUID(value *uuid.UUID) *uuid.UUID {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}

func problemSaveActor(ctx context.Context) (uuid.UUID, uuid.UUID, error) {
	userID, userOK := authctx.UserID(ctx)
	sessionID, sessionOK := authctx.SessionID(ctx)
	if !userOK || !sessionOK || userID == uuid.Nil || sessionID == uuid.Nil {
		return uuid.Nil, uuid.Nil, ports.ErrProblemSaveDenied
	}
	return userID, sessionID, nil
}

func normalizeSaveReason(value string) (string, error) {
	normalized := strings.TrimSpace(value)
	if normalized == "" || !utf8.ValidString(normalized) ||
		strings.IndexByte(normalized, 0) >= 0 ||
		len(normalized) > problemcontract.MaximumPublicationReasonBytes {
		return "", ports.ErrInvalidProblemSave
	}
	return normalized, nil
}

func testcaseCount(groups []ports.ProblemSaveTestcaseGroup) int {
	total := 0
	for _, group := range groups {
		total += len(group.Cases)
	}
	return total
}

func (service *problemSaveService) timestamp() (time.Time, error) {
	value := service.clock().UTC()
	if value.IsZero() {
		return time.Time{}, ports.ErrInvalidProblemSave
	}
	return value.Truncate(time.Microsecond), nil
}

func (service *problemSaveService) identifier() (uuid.UUID, error) {
	value := service.newID()
	if value == uuid.Nil {
		return uuid.Nil, ports.ErrInvalidProblemSave
	}
	return value, nil
}

func invalidProblemSaveDependencies(dependencies ProblemSaveDependencies) bool {
	return nilDependency(dependencies.Transactions) ||
		nilDependency(dependencies.Repository) ||
		nilDependency(dependencies.TestPackages) ||
		nilDependency(dependencies.Authorizer) ||
		nilDependency(dependencies.Catalog) ||
		nilDependency(dependencies.Runtimes) ||
		nilDependency(dependencies.Checkers) ||
		nilDependency(dependencies.Taxonomy) ||
		nilDependency(dependencies.Renderer) ||
		nilDependency(dependencies.Content) ||
		nilDependency(dependencies.Audit) ||
		nilDependency(dependencies.Outbox)
}
