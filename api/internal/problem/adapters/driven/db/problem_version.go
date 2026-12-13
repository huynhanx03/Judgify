package db

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"reflect"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	commonEnt "github.com/huynhanx03/go-common/pkg/database/ent"
	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/problem"
	"github.com/huynhanx03/judgify/internal/ent/generate/problemversion"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
	"github.com/huynhanx03/judgify/internal/problem/testpackage"
)

var ErrInvalidProblemVersionRepository = errors.New("problem version repository: invalid dependency")

// ProblemVersionRepository persists immutable versions and current-state
// transitions. It never opens a transaction and never returns Ent
// entities across the domain boundary.
type ProblemVersionRepository struct {
	client   *generate.Client
	content  contentrender.Repository
	packages testPackageOpener
}

type testPackageOpener interface {
	Open(context.Context, uuid.UUID, [32]byte) (*testpackage.Package, error)
}

func NewProblemVersionRepository(
	client *generate.Client,
	content contentrender.Repository,
	packageOpeners ...testPackageOpener,
) (*ProblemVersionRepository, error) {
	if client == nil || nilProblemVersionDependency(content) ||
		len(packageOpeners) > 1 {
		return nil, ErrInvalidProblemVersionRepository
	}
	var packages testPackageOpener
	if len(packageOpeners) == 1 {
		if nilProblemVersionDependency(packageOpeners[0]) {
			return nil, ErrInvalidProblemVersionRepository
		}
		packages = packageOpeners[0]
	}
	return &ProblemVersionRepository{
		client:   client,
		content:  content,
		packages: packages,
	}, nil
}

func invalidProblemVersionRepository(repository *ProblemVersionRepository) bool {
	return repository == nil ||
		repository.client == nil ||
		nilProblemVersionDependency(repository.content)
}

func nilProblemVersionDependency(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}

var (
	_ ports.PublicationRepository          = (*ProblemVersionRepository)(nil)
	_ ports.ProblemSaveRepository          = (*ProblemVersionRepository)(nil)
	_ ports.AuthoringQueryRepository       = (*ProblemVersionRepository)(nil)
	_ ports.ImmutableProblemReader         = (*ProblemVersionRepository)(nil)
	_ ports.PublishedTestPackageRepository = (*ProblemVersionRepository)(nil)
)

func (repository *ProblemVersionRepository) LockAggregate(
	ctx context.Context,
	problemID uuid.UUID,
) (entity.ProblemAggregate, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || problemID == uuid.Nil {
		return entity.ProblemAggregate{}, ErrInvalidProblemVersionRepository
	}
	if err := ctx.Err(); err != nil {
		return entity.ProblemAggregate{}, err
	}
	client, err := platformtx.Client(ctx, nil)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	record, err := client.Problem.Query().
		Where(problem.ID(problemID)).
		ForUpdate().
		Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, mapPublicationReadError(err)
	}
	aggregate, err := aggregateFromRecord(record)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	return repository.attachCurrentVersion(ctx, client, record, aggregate)
}

func (repository *ProblemVersionRepository) NextVersionNumbers(
	ctx context.Context,
	problemID uuid.UUID,
) (ports.SaveVersionNumbers, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || problemID == uuid.Nil {
		return ports.SaveVersionNumbers{}, ErrInvalidProblemVersionRepository
	}
	client, err := platformtx.Client(ctx, nil)
	if err != nil {
		return ports.SaveVersionNumbers{}, err
	}
	problemRecord, err := client.Problem.Query().
		Where(problem.ID(problemID)).
		Only(ctx)
	if err != nil {
		return ports.SaveVersionNumbers{}, mapAuthoringReadError(err)
	}
	next := int64(problemRecord.Version) + 1
	if next > problemcontract.MaximumProblemVersionNumber ||
		next > problemcontract.MaximumTestsetRevisionNumber {
		return ports.SaveVersionNumbers{}, ErrInvalidProblemVersionRepository
	}
	return ports.SaveVersionNumbers{
		Version:         next,
		TestsetRevision: next,
	}, nil
}

func (repository *ProblemVersionRepository) ResolveAssets(
	ctx context.Context,
	candidates []entity.TestAsset,
) ([]entity.TestAsset, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || len(candidates) == 0 {
		return nil, ErrInvalidProblemVersionRepository
	}
	if len(candidates) > problemcontract.MaximumTestCases*2 {
		return nil, ErrInvalidProblemVersionRepository
	}
	seen := make(map[[sha256Size]byte]struct{}, len(candidates))
	for _, candidate := range candidates {
		if err := candidate.ValidateMetadata(); err != nil {
			return nil, err
		}
		if _, duplicate := seen[candidate.SHA256]; duplicate {
			return nil, entity.ErrTestAssetIntegrity
		}
		seen[candidate.SHA256] = struct{}{}
	}
	resolved := make([]entity.TestAsset, 0, len(candidates))
	for _, candidate := range candidates {
		resolved = append(resolved, cloneTestAssetValue(candidate))
	}
	return resolved, nil
}

func cloneTestAssetValue(value entity.TestAsset) entity.TestAsset {
	value.Content = append([]byte(nil), value.Content...)
	return value
}

func (repository *ProblemVersionRepository) StoreTestset(
	ctx context.Context,
	testset entity.TestsetRevision,
) error {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil {
		return ErrInvalidProblemVersionRepository
	}
	if err := testset.ValidateStructure(); err != nil {
		return err
	}
	if testset.PackageChecksum == ([32]byte{}) {
		return entity.ErrInvalidTestsetRevision
	}
	return testset.ValidateStructure()
}

func (repository *ProblemVersionRepository) StoreProblemVersion(
	ctx context.Context,
	version entity.ProblemVersion,
) error {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil {
		return ErrInvalidProblemVersionRepository
	}
	if err := version.Validate(); err != nil {
		return err
	}
	client, err := platformtx.Client(ctx, nil)
	if err != nil {
		return err
	}
	snapshot, err := json.Marshal(version)
	if err != nil {
		return fmt.Errorf("encode current problem snapshot: %w", err)
	}
	storedSnapshot, err := canonicalProblemVersionSnapshot(ctx, client, snapshot)
	if err != nil {
		return fmt.Errorf("canonicalize current problem snapshot: %w", err)
	}
	checksum := sha256.Sum256(storedSnapshot)
	_, err = client.ProblemVersion.Create().
		SetID(version.ID).
		SetProblemID(version.ProblemID).
		SetVersion(version.Version).
		SetSnapshot(jsontext.Value(snapshot)).
		SetSnapshotChecksum(checksum[:]).
		SetCreatedBy(version.CreatedBy).
		SetCreatedAt(version.CreatedAt.UTC()).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("store immutable problem version: %w", err)
	}
	return nil
}

func canonicalProblemVersionSnapshot(
	ctx context.Context,
	client *generate.Client,
	snapshot []byte,
) ([]byte, error) {
	if ctx == nil || client == nil || len(snapshot) == 0 {
		return nil, ErrInvalidProblemVersionRepository
	}
	rows, err := client.ProblemVersion.QueryContext(ctx, `SELECT $1::jsonb::text`, string(snapshot))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, ErrInvalidProblemVersionRepository
	}
	var canonical string
	if err := rows.Scan(&canonical); err != nil {
		return nil, err
	}
	if rows.Next() {
		return nil, ErrInvalidProblemVersionRepository
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return []byte(canonical), nil
}

func (repository *ProblemVersionRepository) AdvanceVersion(
	ctx context.Context,
	problemID uuid.UUID,
	expectedVersion int64,
	selection entity.RenderSelection,
	savedAt time.Time,
) (entity.ProblemAggregate, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || problemID == uuid.Nil || expectedVersion < 1 ||
		savedAt.IsZero() {
		return entity.ProblemAggregate{}, ErrInvalidProblemVersionRepository
	}
	if err := selection.Validate(); err != nil {
		return entity.ProblemAggregate{}, err
	}
	client, err := platformtx.Client(ctx, nil)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	versionRecord, err := client.ProblemVersion.Query().
		Where(
			problemversion.ID(selection.ProblemVersionID),
			problemversion.ProblemID(problemID),
			problemversion.Version(expectedVersion+1),
		).
		Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, errors.Join(ports.ErrProblemSaveConflict, err)
	}
	version, err := decodeVersionRecord(versionRecord)
	if err != nil || version.RenderSourceID != selection.SourceID ||
		version.RenderSourceKind != selection.SourceKind ||
		version.RenderSourceChecksum != selection.SourceChecksum {
		return entity.ProblemAggregate{}, errors.Join(ports.ErrProblemSaveConflict, err)
	}
	problemRecord, err := client.Problem.Query().Where(problem.ID(problemID)).Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, mapAuthoringReadError(err)
	}
	if problemRecord.StatusID == problemcontract.StatusArchived {
		hasSavedVersion, err := client.ProblemVersion.Query().
			Where(
				problemversion.ProblemID(problemID),
				problemversion.Version(expectedVersion),
			).
			Exist(ctx)
		if err != nil || hasSavedVersion {
			return entity.ProblemAggregate{}, ports.ErrProblemSaveConflict
		}
	}
	update := client.Problem.Update().
		Where(
			problem.ID(problemID),
			problem.StatusIDIn(problemcontract.StatusPublished, problemcontract.StatusArchived),
		).
		SetUpdatedAt(savedAt.UTC()).
		SetStatusID(problemcontract.StatusPublished).
		SetTitle(version.Title).
		SetDescription(string(version.StatementMarkdown)).
		SetDifficultyID(version.Reward.DifficultyID).
		SetCPUTimeLimitMs(version.Limits.CPUTimeMilliseconds).
		SetWallTimeLimitMs(version.Limits.WallTimeMilliseconds).
		SetMemoryLimitKB(version.Limits.MemoryKilobytes).
		SetOutputLimitBytes(version.Limits.OutputBytes).
		SetProcessLimit(version.Limits.ProcessCount).
		SetCheckerKey(version.CheckerKey).
		SetCheckerVersion(version.CheckerVersion).
		SetCheckerConfig(jsontext.Value(version.CheckerConfig)).
		SetAllowedRuntimeKeys(append([]string(nil), version.AllowedRuntimeKeys...)).
		SetTestPackageSha256(append([]byte(nil), version.TestPackageChecksum[:]...)).
		SetTestCount(version.TestCount).
		SetRenderArtifactID(version.RenderArtifactID).
		ClearTags()
	for _, tag := range version.Reward.Tags.Items {
		update.AddTagIDs(tag.TagID)
	}
	affected, err := update.Save(commonEnt.WithExpectedVersion(ctx, expectedVersion))
	if err != nil {
		if errors.Is(err, commonEnt.ErrVersionConflict) {
			return entity.ProblemAggregate{}, ports.ErrProblemSaveConflict
		}
		return entity.ProblemAggregate{}, fmt.Errorf("update current problem version: %w", err)
	}
	if affected != 1 {
		return entity.ProblemAggregate{}, ports.ErrProblemSaveConflict
	}
	record, err := client.Problem.Query().Where(problem.ID(problemID)).Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, mapAuthoringReadError(err)
	}
	aggregate, err := aggregateFromRecord(record)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	aggregate.Current = &selection
	return repository.attachCurrentVersion(ctx, client, record, aggregate)
}

func (repository *ProblemVersionRepository) LoadAuthoringAggregate(
	ctx context.Context,
	problemID uuid.UUID,
) (entity.ProblemAggregate, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || problemID == uuid.Nil {
		return entity.ProblemAggregate{}, ErrInvalidProblemVersionRepository
	}
	if err := ctx.Err(); err != nil {
		return entity.ProblemAggregate{}, err
	}
	record, err := repository.client.Problem.Query().
		Where(problem.ID(problemID)).
		Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return entity.ProblemAggregate{}, ports.ErrAuthoringStateNotFound
		}
		return entity.ProblemAggregate{}, fmt.Errorf(
			"load problem authoring aggregate: %w",
			err,
		)
	}
	aggregate, err := aggregateFromRecord(record)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	aggregate, err = repository.attachCurrentVersion(ctx, repository.client, record, aggregate)
	if err != nil {
		if generate.IsNotFound(err) {
			return entity.ProblemAggregate{}, ports.ErrAuthoringStateNotFound
		}
		return entity.ProblemAggregate{}, err
	}
	if aggregate.Current == nil {
		return entity.ProblemAggregate{}, ports.ErrAuthoringStateNotFound
	}
	return aggregate, nil
}

func (repository *ProblemVersionRepository) LoadAuthoringState(
	ctx context.Context,
	aggregate entity.ProblemAggregate,
) (ports.AuthoringState, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || aggregate.ID == uuid.Nil || aggregate.Current == nil {
		return ports.AuthoringState{}, ErrInvalidProblemVersionRepository
	}
	if err := ctx.Err(); err != nil {
		return ports.AuthoringState{}, err
	}
	candidate, err := repository.loadCandidate(
		ctx,
		repository.client,
		aggregate,
		aggregate.Current.ProblemVersionID,
		uuid.Nil,
	)
	if err != nil {
		if errors.Is(err, ports.ErrPublicationNotFound) {
			return ports.AuthoringState{}, ports.ErrAuthoringStateNotFound
		}
		return ports.AuthoringState{}, err
	}
	problemRecord, err := repository.client.Problem.Query().
		Where(problem.ID(aggregate.ID)).
		Only(ctx)
	if err != nil {
		return ports.AuthoringState{}, mapAuthoringReadError(err)
	}
	candidate.Testset, err = repository.loadTestsetPackage(
		ctx,
		problemRecord.TenantID,
		candidate.ProblemVersion,
		allContent,
	)
	if err != nil {
		return ports.AuthoringState{}, err
	}
	state, err := projectAuthoringState(ctx, candidate)
	if err != nil {
		return ports.AuthoringState{}, err
	}
	versions, err := repository.client.ProblemVersion.Query().
		Where(problemversion.ProblemID(aggregate.ID)).
		Order(problemversion.ByVersion(sql.OrderDesc())).
		Select(
			problemversion.FieldID,
			problemversion.FieldVersion,
			problemversion.FieldCreatedAt,
		).
		All(ctx)
	if err != nil {
		return ports.AuthoringState{}, fmt.Errorf("list problem versions: %w", err)
	}
	state.Versions = make([]ports.ProblemVersionSummary, len(versions))
	for index, version := range versions {
		state.Versions[index] = ports.ProblemVersionSummary{
			ID:        version.ID,
			Version:   version.Version,
			CreatedAt: version.CreatedAt.UTC(),
			Current:   version.Version == aggregate.Version,
		}
	}
	return state, nil
}

func (repository *ProblemVersionRepository) LoadPublishedTestset(
	ctx context.Context,
	problemID uuid.UUID,
) (entity.TestsetRevision, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || problemID == uuid.Nil {
		return entity.TestsetRevision{}, ErrInvalidProblemVersionRepository
	}
	if err := ctx.Err(); err != nil {
		return entity.TestsetRevision{}, err
	}
	client := repository.client
	record, err := client.Problem.Query().
		Where(
			problem.ID(problemID),
			problem.StatusIDEQ(problemcontract.StatusPublished),
			problemNotReservedByActiveContest(),
		).
		Only(ctx)
	if err != nil {
		return entity.TestsetRevision{}, mapPublicationReadError(err)
	}
	aggregate, err := aggregateFromRecord(record)
	if err != nil {
		return entity.TestsetRevision{}, errors.Join(
			ports.ErrPublicationNotFound,
			err,
		)
	}
	aggregate, err = repository.attachCurrentVersion(ctx, client, record, aggregate)
	if err != nil {
		return entity.TestsetRevision{}, errors.Join(ports.ErrPublicationNotFound, err)
	}
	if aggregate.Current == nil {
		return entity.TestsetRevision{}, ports.ErrPublicationNotFound
	}
	version, err := repository.currentVersion(ctx, client, record)
	if err != nil {
		return entity.TestsetRevision{}, errors.Join(ports.ErrPublicationNotFound, err)
	}
	selection, err := selectionForProblemVersion(version)
	if err != nil || *aggregate.Current != selection {
		return entity.TestsetRevision{}, entity.ErrInvalidProblemVersion
	}
	return repository.loadTestsetPackage(ctx, record.TenantID, version, sampleContent)
}

func (repository *ProblemVersionRepository) FindPublishedTestPackage(
	ctx context.Context,
	problemID uuid.UUID,
) ([32]byte, error) {
	if invalidProblemVersionRepository(repository) || ctx == nil || problemID == uuid.Nil {
		return [32]byte{}, ErrInvalidProblemVersionRepository
	}
	if err := ctx.Err(); err != nil {
		return [32]byte{}, err
	}
	record, err := repository.client.Problem.Query().
		Where(
			problem.ID(problemID),
			problem.StatusIDEQ(problemcontract.StatusPublished),
			problemNotReservedByActiveContest(),
		).
		Only(ctx)
	if err != nil {
		return [32]byte{}, mapPublicationReadError(err)
	}
	aggregate, err := aggregateFromRecord(record)
	if err != nil {
		return [32]byte{}, errors.Join(ports.ErrPublicationNotFound, err)
	}
	aggregate, err = repository.attachCurrentVersion(ctx, repository.client, record, aggregate)
	if err != nil || aggregate.Current == nil {
		return [32]byte{}, errors.Join(ports.ErrPublicationNotFound, err)
	}
	version, err := repository.currentVersion(ctx, repository.client, record)
	if err != nil || aggregate.Current == nil || version.ID != aggregate.Current.ProblemVersionID || version.ProblemID != problemID {
		return [32]byte{}, errors.Join(ports.ErrPublicationNotFound, err)
	}
	return version.TestPackageChecksum, nil
}

func (repository *ProblemVersionRepository) loadCandidate(
	ctx context.Context,
	client *generate.Client,
	aggregate entity.ProblemAggregate,
	problemVersionID uuid.UUID,
	expectedTestsetRevisionID uuid.UUID,
) (entity.ProblemVersionContent, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || client == nil || aggregate.ID == uuid.Nil ||
		problemVersionID == uuid.Nil || aggregate.Current == nil ||
		aggregate.Current.ProblemVersionID != problemVersionID {
		return entity.ProblemVersionContent{}, ErrInvalidProblemVersionRepository
	}
	problemRecord, err := client.Problem.Query().Where(problem.ID(aggregate.ID)).Only(ctx)
	if err != nil {
		return entity.ProblemVersionContent{}, mapPublicationReadError(err)
	}
	versionRecord, err := client.ProblemVersion.Query().
		Where(problemversion.ID(problemVersionID), problemversion.ProblemID(aggregate.ID)).
		Only(ctx)
	if err != nil {
		return entity.ProblemVersionContent{}, mapPublicationReadError(err)
	}
	version, err := decodeVersionRecord(versionRecord)
	if err != nil {
		return entity.ProblemVersionContent{}, err
	}
	if version.ID != problemVersionID || version.ProblemID != aggregate.ID {
		return entity.ProblemVersionContent{}, ports.ErrPublicationNotFound
	}
	testsetRevisionID := version.TestsetRevisionID
	if expectedTestsetRevisionID != uuid.Nil &&
		testsetRevisionID != expectedTestsetRevisionID {
		return entity.ProblemVersionContent{}, ports.ErrPublicationNotFound
	}
	testset, err := repository.loadTestsetPackage(
		ctx,
		problemRecord.TenantID,
		version,
		metadataOnly,
	)
	if err != nil {
		return entity.ProblemVersionContent{}, err
	}

	selection, err := selectionForProblemVersion(version)
	if err != nil {
		return entity.ProblemVersionContent{}, err
	}
	aggregate.Current = &selection
	source, err := repository.content.GetSource(ctx, selection.SourceID)
	if err != nil {
		return entity.ProblemVersionContent{}, fmt.Errorf("load problem render source: %w", err)
	}
	artifact, err := repository.content.GetArtifact(ctx, selection.ArtifactID)
	if err != nil {
		return entity.ProblemVersionContent{}, fmt.Errorf("load problem render artifact: %w", err)
	}
	candidate := entity.ProblemVersionContent{
		Aggregate:      aggregate,
		ProblemVersion: version,
		Testset:        testset,
		Source:         source,
		Artifact:       artifact,
	}
	if err := candidate.Validate(); err != nil {
		return entity.ProblemVersionContent{}, err
	}
	return candidate, nil
}

func projectAuthoringState(
	ctx context.Context,
	candidate entity.ProblemVersionContent,
) (ports.AuthoringState, error) {
	if ctx == nil {
		return ports.AuthoringState{}, ErrInvalidProblemVersionRepository
	}
	if err := candidate.Validate(); err != nil {
		return ports.AuthoringState{}, err
	}
	tagIDs := make([]uuid.UUID, len(candidate.ProblemVersion.Reward.Tags.Items))
	for index, item := range candidate.ProblemVersion.Reward.Tags.Items {
		tagIDs[index] = item.TagID
	}
	diagnostics := make([]string, len(candidate.Artifact.Diagnostics))
	for index, diagnostic := range candidate.Artifact.Diagnostics {
		diagnostics[index] = diagnostic.Code
	}
	groups := make(
		[]ports.AuthoringTestcaseGroup,
		len(candidate.Testset.Groups),
	)
	decoder := entity.IdentityAssetDecoder{}
	for groupIndex, group := range candidate.Testset.Groups {
		groups[groupIndex] = ports.AuthoringTestcaseGroup{
			StopOnFailure: group.StopOnFailure,
			Cases:         make([]ports.AuthoringTestcase, len(group.Cases)),
		}
		for caseIndex, testcase := range group.Cases {
			input, err := decoder.Decode(ctx, testcase.InputAsset)
			if err != nil {
				return ports.AuthoringState{}, fmt.Errorf(
					"decode authoring testcase input: %w",
					err,
				)
			}
			expected, err := decoder.Decode(ctx, testcase.ExpectedAsset)
			if err != nil {
				return ports.AuthoringState{}, fmt.Errorf(
					"decode authoring testcase output: %w",
					err,
				)
			}
			groups[groupIndex].Cases[caseIndex] = ports.AuthoringTestcase{
				TestCaseID:     testcase.TestCaseID,
				Kind:           testcase.Kind,
				Input:          string(input),
				ExpectedOutput: string(expected),
			}
		}
	}
	return ports.AuthoringState{
		ProblemID:           candidate.Aggregate.ID,
		Status:              candidate.Aggregate.Status,
		Version:             candidate.Aggregate.Version,
		ProblemVersionID:    candidate.ProblemVersion.ID,
		TestsetRevisionID:   candidate.Testset.ID,
		Title:               candidate.ProblemVersion.Title,
		StatementMarkdown:   string(candidate.ProblemVersion.StatementMarkdown),
		DifficultyID:        candidate.ProblemVersion.Reward.DifficultyID,
		TagIDs:              tagIDs,
		Limits:              candidate.ProblemVersion.Limits,
		CheckerKey:          candidate.ProblemVersion.CheckerKey,
		CheckerVersion:      candidate.ProblemVersion.CheckerVersion,
		CheckerConfig:       append(json.RawMessage(nil), candidate.ProblemVersion.CheckerConfig...),
		AllowedRuntimeKeys:  append([]string(nil), candidate.ProblemVersion.AllowedRuntimeKeys...),
		ArtifactStatus:      candidate.Artifact.Status,
		ArtifactDiagnostics: diagnostics,
		SavedAt:             candidate.ProblemVersion.CreatedAt,
		Groups:              groups,
	}, nil
}

func (repository *ProblemVersionRepository) Archive(
	ctx context.Context,
	problemID uuid.UUID,
	expectedVersion int64,
	archivedAt time.Time,
) (entity.ProblemAggregate, error) {
	return repository.ChangeStatus(
		ctx,
		problemID,
		expectedVersion,
		problemcontract.StatusPublished,
		problemcontract.StatusArchived,
		archivedAt,
	)
}

func (repository *ProblemVersionRepository) Restore(
	ctx context.Context,
	problemID uuid.UUID,
	expectedVersion int64,
	restoredAt time.Time,
) (entity.ProblemAggregate, error) {
	return repository.ChangeStatus(
		ctx,
		problemID,
		expectedVersion,
		problemcontract.StatusArchived,
		problemcontract.StatusPublished,
		restoredAt,
	)
}

func (repository *ProblemVersionRepository) ChangeStatus(
	ctx context.Context,
	problemID uuid.UUID,
	expectedVersion int64,
	fromStatus int,
	toStatus int,
	changedAt time.Time,
) (entity.ProblemAggregate, error) {
	if invalidProblemVersionRepository(repository) ||
		ctx == nil || problemID == uuid.Nil || expectedVersion < 1 ||
		changedAt.IsZero() ||
		(fromStatus != problemcontract.StatusPublished && fromStatus != problemcontract.StatusArchived) ||
		(toStatus != problemcontract.StatusPublished && toStatus != problemcontract.StatusArchived) ||
		fromStatus == toStatus {
		return entity.ProblemAggregate{}, ErrInvalidProblemVersionRepository
	}
	client, err := platformtx.Client(ctx, nil)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	problemRecord, err := client.Problem.Query().
		Where(problem.ID(problemID)).
		Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, mapPublicationReadError(err)
	}
	if problemRecord.StatusID != fromStatus ||
		int64(problemRecord.Version) != expectedVersion {
		return entity.ProblemAggregate{}, ports.ErrPublicationConflict
	}
	current, err := repository.currentVersion(ctx, client, problemRecord)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	changed := current
	changed.ID = uuid.New()
	changed.Version = expectedVersion + 1
	changed.Status = toStatus
	changed.CreatedAt = changedAt.UTC()
	if actorID, ok := authctx.UserID(ctx); ok {
		changed.CreatedBy = actorID
	}
	checksum, err := changed.ComputeContentChecksum()
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	changed.ContentChecksum = checksum
	if err := repository.StoreProblemVersion(ctx, changed); err != nil {
		return entity.ProblemAggregate{}, fmt.Errorf("store status-changed problem version: %w", err)
	}
	affected, err := client.Problem.Update().
		Where(problem.ID(problemID), problem.StatusIDEQ(fromStatus)).
		SetStatusID(toStatus).
		SetUpdatedAt(changedAt.UTC()).
		Save(commonEnt.WithExpectedVersion(ctx, expectedVersion))
	if err != nil {
		if errors.Is(err, commonEnt.ErrVersionConflict) {
			return entity.ProblemAggregate{}, ports.ErrPublicationConflict
		}
		return entity.ProblemAggregate{}, fmt.Errorf("change problem status: %w", err)
	}
	if affected != 1 {
		return entity.ProblemAggregate{}, ports.ErrPublicationConflict
	}
	record, err := client.Problem.Query().Where(problem.ID(problemID)).Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, mapPublicationReadError(err)
	}
	aggregate, err := aggregateFromRecord(record)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	return repository.attachCurrentVersion(ctx, client, record, aggregate)
}

func (repository *ProblemVersionRepository) Rollback(
	ctx context.Context,
	problemID uuid.UUID,
	targetVersionID uuid.UUID,
	expectedVersion int64,
	newVersionID uuid.UUID,
	actorID uuid.UUID,
	rolledBackAt time.Time,
) (entity.ProblemAggregate, error) {
	if invalidProblemVersionRepository(repository) || ctx == nil ||
		problemID == uuid.Nil || targetVersionID == uuid.Nil ||
		expectedVersion < 1 || newVersionID == uuid.Nil || actorID == uuid.Nil ||
		rolledBackAt.IsZero() {
		return entity.ProblemAggregate{}, ErrInvalidProblemVersionRepository
	}
	client, err := platformtx.Client(ctx, nil)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	current, err := client.Problem.Query().
		Where(problem.ID(problemID)).
		Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, mapPublicationReadError(err)
	}
	if int64(current.Version) != expectedVersion {
		return entity.ProblemAggregate{}, ports.ErrPublicationConflict
	}
	targetRecord, err := client.ProblemVersion.Query().
		Where(
			problemversion.ID(targetVersionID),
			problemversion.ProblemID(problemID),
		).
		Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, mapPublicationReadError(err)
	}
	target, err := decodeVersionRecord(targetRecord)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	if target.Version >= expectedVersion {
		return entity.ProblemAggregate{}, ports.ErrPublicationConflict
	}

	restored := target
	restored.ID = newVersionID
	restored.Version = expectedVersion + 1
	restored.Status = current.StatusID
	restored.CreatedBy = actorID
	restored.CreatedAt = rolledBackAt.UTC()
	restored.ContentChecksum, err = restored.ComputeContentChecksum()
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	if err := restored.Validate(); err != nil {
		return entity.ProblemAggregate{}, err
	}
	if err := repository.StoreProblemVersion(ctx, restored); err != nil {
		return entity.ProblemAggregate{}, fmt.Errorf("store rolled-back problem version: %w", err)
	}

	update := client.Problem.Update().
		Where(problem.ID(problemID), problem.StatusIDEQ(current.StatusID)).
		SetUpdatedAt(rolledBackAt.UTC()).
		SetTitle(restored.Title).
		SetDescription(string(restored.StatementMarkdown)).
		SetDifficultyID(restored.Reward.DifficultyID).
		SetCPUTimeLimitMs(restored.Limits.CPUTimeMilliseconds).
		SetWallTimeLimitMs(restored.Limits.WallTimeMilliseconds).
		SetMemoryLimitKB(restored.Limits.MemoryKilobytes).
		SetOutputLimitBytes(restored.Limits.OutputBytes).
		SetProcessLimit(restored.Limits.ProcessCount).
		SetCheckerKey(restored.CheckerKey).
		SetCheckerVersion(restored.CheckerVersion).
		SetCheckerConfig(jsontext.Value(restored.CheckerConfig)).
		SetAllowedRuntimeKeys(append([]string(nil), restored.AllowedRuntimeKeys...)).
		SetTestPackageSha256(append([]byte(nil), restored.TestPackageChecksum[:]...)).
		SetTestCount(restored.TestCount).
		SetRenderArtifactID(restored.RenderArtifactID).
		ClearTags()
	for _, tag := range restored.Reward.Tags.Items {
		update.AddTagIDs(tag.TagID)
	}
	affected, err := update.Save(commonEnt.WithExpectedVersion(ctx, expectedVersion))
	if err != nil {
		if errors.Is(err, commonEnt.ErrVersionConflict) {
			return entity.ProblemAggregate{}, ports.ErrPublicationConflict
		}
		return entity.ProblemAggregate{}, fmt.Errorf("restore problem version: %w", err)
	}
	if affected != 1 {
		return entity.ProblemAggregate{}, ports.ErrPublicationConflict
	}
	updated, err := client.Problem.Query().Where(problem.ID(problemID)).Only(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, mapPublicationReadError(err)
	}
	aggregate, err := aggregateFromRecord(updated)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	return repository.attachCurrentVersion(ctx, client, updated, aggregate)
}

func aggregateFromRecord(record *generate.Problem) (entity.ProblemAggregate, error) {
	if record == nil {
		return entity.ProblemAggregate{}, ports.ErrPublicationNotFound
	}
	aggregate := entity.ProblemAggregate{
		ID:        record.ID,
		AuthorID:  record.AuthorID,
		Status:    record.StatusID,
		Version:   int64(record.Version),
		CreatedAt: record.CreatedAt.UTC(),
		UpdatedAt: record.UpdatedAt.UTC(),
	}
	return aggregate, nil
}

func (repository *ProblemVersionRepository) attachCurrentVersion(
	ctx context.Context,
	client *generate.Client,
	record *generate.Problem,
	aggregate entity.ProblemAggregate,
) (entity.ProblemAggregate, error) {
	version, err := repository.currentVersion(ctx, client, record)
	if err != nil {
		if generate.IsNotFound(err) && record.StatusID == problemcontract.StatusArchived && record.Version == 1 {
			if err := aggregate.Validate(); err != nil {
				return entity.ProblemAggregate{}, err
			}
			return aggregate, nil
		}
		return entity.ProblemAggregate{}, err
	}
	selection, err := selectionForProblemVersion(version)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	aggregate.Current = &selection
	if err := aggregate.Validate(); err != nil {
		return entity.ProblemAggregate{}, err
	}
	return aggregate, nil
}

func (repository *ProblemVersionRepository) currentVersion(
	ctx context.Context,
	client *generate.Client,
	record *generate.Problem,
) (entity.ProblemVersion, error) {
	version, err := client.ProblemVersion.Query().
		Where(
			problemversion.ProblemID(record.ID),
			problemversion.Version(int64(record.Version)),
		).
		Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return entity.ProblemVersion{}, err
		}
		return entity.ProblemVersion{}, fmt.Errorf("load current problem version: %w", err)
	}
	return decodeVersionRecord(version)
}

func decodeVersionRecord(record *generate.ProblemVersion) (entity.ProblemVersion, error) {
	if record == nil {
		return entity.ProblemVersion{}, entity.ErrInvalidProblemVersion
	}
	checksum := sha256.Sum256(record.Snapshot)
	if len(record.SnapshotChecksum) != sha256Size || !reflect.DeepEqual(checksum[:], record.SnapshotChecksum) {
		return entity.ProblemVersion{}, entity.ErrProblemVersionChecksum
	}
	version, err := decodeProblemVersionSnapshot(record.Snapshot)
	if err != nil {
		return entity.ProblemVersion{}, err
	}
	if version.ID != record.ID || version.ProblemID != record.ProblemID ||
		version.Version != record.Version {
		return entity.ProblemVersion{}, entity.ErrInvalidProblemVersion
	}
	return version, nil
}

func selectionForProblemVersion(version entity.ProblemVersion) (entity.RenderSelection, error) {
	selection := entity.RenderSelection{
		ProblemVersionID: version.ID,
		SourceID:         version.RenderSourceID,
		SourceKind:       version.RenderSourceKind,
		SourceChecksum:   version.RenderSourceChecksum,
		ArtifactID:       version.RenderArtifactID,
	}
	if err := selection.Validate(); err != nil {
		return entity.RenderSelection{}, err
	}
	return selection, nil
}

type sourceKind interface{ String() string }

func selectionFromRecord[K sourceKind](
	problemVersionID *uuid.UUID,
	sourceID *uuid.UUID,
	kind *K,
	checksum *[]byte,
	artifactID *uuid.UUID,
) (*entity.RenderSelection, error) {
	// Ent represents a nullable PostgreSQL bytea as a pointer to a nil slice
	// when the database value is NULL. Normalize that generated-client detail
	// at the adapter boundary. A pointer to a non-nil empty slice remains
	// present and is rejected below as a corrupt digest.
	if checksum != nil && *checksum == nil {
		checksum = nil
	}
	nulls := 0
	if problemVersionID == nil {
		nulls++
	}
	if sourceID == nil {
		nulls++
	}
	if kind == nil {
		nulls++
	}
	if checksum == nil {
		nulls++
	}
	if artifactID == nil {
		nulls++
	}
	if nulls == 5 {
		return nil, nil
	}
	if nulls != 0 {
		return nil, entity.ErrInvalidRenderSelection
	}
	digest, err := digestFromBytes(*checksum)
	if err != nil {
		return nil, err
	}
	selection := &entity.RenderSelection{
		ProblemVersionID: *problemVersionID,
		SourceID:         *sourceID,
		SourceKind:       (*kind).String(),
		SourceChecksum:   digest,
		ArtifactID:       *artifactID,
	}
	if err := selection.Validate(); err != nil {
		return nil, err
	}
	return selection, nil
}

func decodeProblemVersionSnapshot(encoded []byte) (entity.ProblemVersion, error) {
	var version entity.ProblemVersion
	if err := decodeIntoProblemVersionSnapshot(encoded, &version); err != nil {
		return entity.ProblemVersion{}, errors.Join(entity.ErrInvalidProblemVersion, err)
	}
	if err := version.Validate(); err != nil {
		return entity.ProblemVersion{}, err
	}
	return version, nil
}

func decodeIntoProblemVersionSnapshot(encoded []byte, version *entity.ProblemVersion) error {
	if len(encoded) == 0 || version == nil {
		return entity.ErrInvalidProblemVersion
	}
	if err := json.Unmarshal(encoded, version); err != nil {
		return errors.Join(entity.ErrInvalidProblemVersion, err)
	}
	version.Reward.Checksum = version.RewardChecksum
	return nil
}

func digestFromBytes(value []byte) ([32]byte, error) {
	if len(value) != sha256Size {
		return [32]byte{}, entity.ErrInvalidProblemVersion
	}
	var digest [sha256Size]byte
	copy(digest[:], value)
	if digest == ([sha256Size]byte{}) {
		return [32]byte{}, entity.ErrInvalidProblemVersion
	}
	return digest, nil
}

const sha256Size = 32

func mapPublicationReadError(err error) error {
	if generate.IsNotFound(err) {
		return ports.ErrPublicationNotFound
	}
	return err
}

func mapAuthoringReadError(err error) error {
	if generate.IsNotFound(err) {
		return ports.ErrProblemSaveNotFound
	}
	return err
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := value.UTC()
	return &cloned
}
