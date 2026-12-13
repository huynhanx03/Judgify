package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/problem"
	"github.com/huynhanx03/judgify/internal/ports"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
)

// LoadImmutableProblem resolves only exact, caller-supplied immutable
// identities. It intentionally ignores the aggregate's current published
// pointer so a contest remains stable after a later problem publication or
// archive.
func (repository *ProblemVersionRepository) LoadImmutableProblem(
	ctx context.Context,
	problemID uuid.UUID,
	problemVersionID uuid.UUID,
	testsetRevisionID uuid.UUID,
) (ports.ImmutableProblemProjection, error) {
	if invalidProblemVersionRepository(repository) || repository.packages == nil || ctx == nil ||
		problemID == uuid.Nil || problemVersionID == uuid.Nil ||
		testsetRevisionID == uuid.Nil {
		return ports.ImmutableProblemProjection{},
			ports.ErrInvalidImmutableProblem
	}
	if err := ctx.Err(); err != nil {
		return ports.ImmutableProblemProjection{}, err
	}

	stable, err := repository.client.Problem.Query().
		Where(problem.ID(problemID)).
		WithStats().
		Only(ctx)
	if err != nil {
		return ports.ImmutableProblemProjection{},
			mapImmutableProblemReadError(err)
	}
	if stable.ID != problemID {
		return ports.ImmutableProblemProjection{},
			ports.ErrInvalidImmutableProblem
	}
	var submissionCount, acceptedCount int64
	if stats := stable.Edges.Stats; stats != nil {
		submissionCount = stats.SubmissionCount
		acceptedCount = stats.AcceptedCount
	}

	rows, err := repository.client.Problem.QueryContext(ctx, `
SELECT problem_snapshot
FROM contest_problems
WHERE problem_id = $1
  AND problem_version_id = $2
  AND testset_revision_id = $3
  AND snapshot_checksum IS NOT NULL
ORDER BY created_at, id
LIMIT 1`, problemID, problemVersionID, testsetRevisionID)
	if err != nil {
		return ports.ImmutableProblemProjection{}, fmt.Errorf(
			"read frozen contest problem snapshot: %w",
			err,
		)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return ports.ImmutableProblemProjection{}, fmt.Errorf(
				"read frozen contest problem snapshot: %w",
				err,
			)
		}
		return ports.ImmutableProblemProjection{}, ports.ErrImmutableProblemNotFound
	}
	var encodedSnapshot []byte
	if err := rows.Scan(&encodedSnapshot); err != nil {
		return ports.ImmutableProblemProjection{}, fmt.Errorf(
			"scan frozen contest problem snapshot: %w",
			err,
		)
	}
	if rows.Next() {
		return ports.ImmutableProblemProjection{}, ports.ErrInvalidImmutableProblem
	}
	if err := rows.Err(); err != nil {
		return ports.ImmutableProblemProjection{}, fmt.Errorf(
			"read frozen contest problem snapshot: %w",
			err,
		)
	}
	var version entity.ProblemVersion
	if err := json.Unmarshal(encodedSnapshot, &version); err != nil {
		return ports.ImmutableProblemProjection{}, errors.Join(
			ports.ErrInvalidImmutableProblem,
			err,
		)
	}
	version.Reward.Checksum = version.RewardChecksum
	if err := version.Validate(); err != nil {
		return ports.ImmutableProblemProjection{}, errors.Join(
			ports.ErrInvalidImmutableProblem,
			err,
		)
	}
	if version.ID != problemVersionID ||
		version.ProblemID != problemID ||
		version.TestsetRevisionID != testsetRevisionID {
		return ports.ImmutableProblemProjection{},
			ports.ErrInvalidImmutableProblem
	}
	difficulty, tags, err := repository.loadImmutableTaxonomy(
		ctx,
		version.Reward,
	)
	if err != nil {
		return ports.ImmutableProblemProjection{}, err
	}
	bundle, err := repository.packages.Open(ctx, stable.TenantID, version.TestPackageChecksum)
	if err != nil {
		return ports.ImmutableProblemProjection{}, errors.Join(
			ports.ErrInvalidImmutableProblem,
			err,
		)
	}
	defer func() { _ = bundle.Close() }()
	packageSamples, err := bundle.PublicSamples()
	if err != nil {
		return ports.ImmutableProblemProjection{}, errors.Join(ports.ErrInvalidImmutableProblem, err)
	}
	samples := make([]entity.PublicSample, len(packageSamples))
	for index, sample := range packageSamples {
		samples[index] = entity.PublicSample{
			GroupIndex: sample.GroupIndex, OrderIndex: sample.OrderIndex,
			Input: sample.Input, ExpectedOutput: sample.ExpectedOutput,
		}
	}

	return ports.ImmutableProblemProjection{
		ProblemID:         problemID,
		ProblemVersionID:  version.ID,
		TestsetRevisionID: version.TestsetRevisionID,
		Version:           version.Version,
		Title:             version.Title,
		StatementMarkdown: string(version.StatementMarkdown),
		Difficulty:        difficulty,
		Tags:              tags,
		Limits:            version.Limits,
		AllowedRuntimeKeys: append(
			[]string(nil),
			version.AllowedRuntimeKeys...,
		),
		SubmissionCount: submissionCount,
		AcceptedCount:   acceptedCount,
		CreatedAt:       version.CreatedAt,
		Samples:         samples,
	}, nil
}

func (repository *ProblemVersionRepository) loadImmutableTaxonomy(
	_ context.Context,
	snapshot entity.RewardSnapshot,
) (
	ports.ImmutableDifficultyProjection,
	[]ports.ImmutableTagProjection,
	error,
) {
	if err := snapshot.Validate(); err != nil {
		return ports.ImmutableDifficultyProjection{}, nil,
			ports.ErrInvalidImmutableProblem
	}
	tags := make([]ports.ImmutableTagProjection, len(snapshot.Tags.Items))
	for index, item := range snapshot.Tags.Items {
		tags[index] = ports.ImmutableTagProjection{
			ID: item.TagID, Version: item.TagVersion, Name: item.Name,
		}
	}

	return ports.ImmutableDifficultyProjection{
		ID:          snapshot.DifficultyID,
		Version:     snapshot.DifficultyVersion,
		Name:        snapshot.DifficultyName,
		Level:       snapshot.DifficultyLevel,
		Description: snapshot.DifficultyDescription,
	}, tags, nil
}

func mapImmutableProblemReadError(err error) error {
	if err == nil {
		return nil
	}
	if generate.IsNotFound(err) {
		return ports.ErrImmutableProblemNotFound
	}
	return fmt.Errorf("read immutable problem projection: %w", err)
}
