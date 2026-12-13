package db

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"strings"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	commonEnt "github.com/huynhanx03/go-common/pkg/database/ent"

	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	dbEnt "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/conteststanding"
	"github.com/huynhanx03/judgify/internal/ports"
)

const standingRepoName = "ContestStanding"

// StandingRepository implements ports.StandingRepository.
type StandingRepository struct {
	client *dbEnt.EntClient
}

// NewStandingRepository constructs a StandingRepository.
func NewStandingRepository(client *dbEnt.EntClient) ports.StandingRepository {
	return &StandingRepository{client: client}
}

func (r *StandingRepository) Get(ctx context.Context, contestID, userID uuid.UUID) (*entity.ContestStanding, error) {
	record, err := r.client.DB(ctx).ContestStanding.Query().
		Where(
			conteststanding.ContestIDEQ(contestID),
			conteststanding.UserIDEQ(userID),
		).
		Only(ctx)
	if err != nil {
		return nil, commonEnt.MapEntError(err, standingRepoName)
	}
	standing := ToStandingEntity(record)
	if err := r.attachProblemResults(ctx, contestID, []*entity.ContestStanding{standing}); err != nil {
		return nil, err
	}
	return standing, nil
}

func (r *StandingRepository) Upsert(ctx context.Context, e *entity.ContestStanding) error {
	// Try to find existing standing.
	existing, err := r.client.DB(ctx).ContestStanding.Query().
		Where(
			conteststanding.ContestIDEQ(e.ContestID),
			conteststanding.UserIDEQ(e.UserID),
		).
		Only(ctx)
	if err == nil && existing != nil {
		// Update existing record.
		e.ID = existing.ID
		update := BuildUpdateStanding(r.client.DB(ctx), e)
		record, err := update.Save(commonEnt.WithExpectedVersion(ctx, existing.Version))
		if err != nil {
			if generate.IsNotFound(err) {
				return commonEnt.ErrVersionConflict
			}
			return commonEnt.MapEntError(err, standingRepoName)
		}
		if updated := ToStandingEntity(record); updated != nil {
			*e = *updated
		}
		return nil
	}
	if !generate.IsNotFound(err) {
		return commonEnt.MapEntError(err, standingRepoName)
	}

	// Not found — create new record.
	create := BuildCreateStanding(r.client.DB(ctx), e)
	record, err := create.Save(ctx)
	if err != nil {
		return commonEnt.MapEntError(err, standingRepoName)
	}
	if created := ToStandingEntity(record); created != nil {
		*e = *created
	}
	return nil
}

func (r *StandingRepository) FindByContestID(ctx context.Context, contestID uuid.UUID) ([]*entity.ContestStanding, error) {
	records, err := r.client.DB(ctx).ContestStanding.Query().
		Where(conteststanding.ContestIDEQ(contestID)).
		WithUser().
		All(ctx)
	if err != nil {
		return nil, commonEnt.MapEntError(err, standingRepoName)
	}

	entities := make([]*entity.ContestStanding, len(records))
	for i, record := range records {
		entities[i] = ToStandingEntity(record)
	}
	if err := r.attachProblemResults(ctx, contestID, entities); err != nil {
		return nil, err
	}
	return entities, nil
}

// FindByContestIDWithLimit is deliberately separate from the domain repository
// contract: public callers can detect it and keep a browser response bounded,
// while internal settlement still obtains the complete final table.
func (r *StandingRepository) FindByContestIDWithLimit(
	ctx context.Context,
	contestID uuid.UUID,
	limit int,
) ([]*entity.ContestStanding, error) {
	if limit <= 0 {
		return []*entity.ContestStanding{}, nil
	}
	records, err := r.client.DB(ctx).ContestStanding.Query().
		Where(conteststanding.ContestIDEQ(contestID)).
		WithUser().
		Order(
			conteststanding.ByScore(sql.OrderDesc()),
			conteststanding.ByPenaltySeconds(sql.OrderAsc()),
			conteststanding.ByLastAcceptedElapsedMs(sql.OrderAsc()),
			conteststanding.ByUserID(sql.OrderAsc()),
		).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, commonEnt.MapEntError(err, standingRepoName)
	}

	entities := make([]*entity.ContestStanding, len(records))
	for i, record := range records {
		entities[i] = ToStandingEntity(record)
	}
	if err := r.attachProblemResults(ctx, contestID, entities); err != nil {
		return nil, err
	}
	return entities, nil
}

func (r *StandingRepository) attachProblemResults(
	ctx context.Context,
	contestID uuid.UUID,
	standings []*entity.ContestStanding,
) error {
	if len(standings) == 0 {
		return nil
	}

	byUser := make(map[uuid.UUID]*entity.ContestStanding, len(standings))
	userIDs := make([]string, 0, len(standings))
	for _, standing := range standings {
		if standing == nil || standing.UserID == uuid.Nil || standing.ContestID != contestID {
			return entity.ErrInvalidContestStanding
		}
		byUser[standing.UserID] = standing
		userIDs = append(userIDs, standing.UserID.String())
	}
	rows, err := r.client.DB(ctx).ContestProblemResult.QueryContext(ctx, `
		SELECT result.user_id, problem.problem_id, result.score,
			result.accepted_elapsed_ms, result.wrong_attempts_before_accept
		FROM contest_problem_results AS result
		JOIN contest_problems AS problem
			ON problem.id = result.contest_problem_id
		WHERE result.contest_id = $1 AND result.user_id = ANY($2::uuid[])
		ORDER BY result.user_id, problem.problem_id`,
		contestID, "{"+strings.Join(userIDs, ",")+"}",
	)
	if err != nil {
		return fmt.Errorf("find normalized contest problem results: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			userID, problemID uuid.UUID
			score             int
			elapsed           stdsql.NullInt64
			wrongAttempts     int
		)
		if err := rows.Scan(&userID, &problemID, &score, &elapsed, &wrongAttempts); err != nil {
			return fmt.Errorf("scan normalized contest problem result: %w", err)
		}
		standing := byUser[userID]
		if standing == nil || problemID == uuid.Nil || score < 0 || wrongAttempts < 0 || (elapsed.Valid && elapsed.Int64 < 0) {
			return entity.ErrInvalidContestStanding
		}
		elapsedMS := int64(0)
		if elapsed.Valid {
			elapsedMS = elapsed.Int64
		}
		if standing.ProblemResults == nil {
			standing.ProblemResults = make(map[string]any)
		}
		standing.ProblemResults[problemID.String()] = map[string]any{
			"ac": elapsed.Valid, "score": score, "wa_count": wrongAttempts,
			"time": int(elapsedMS / 1_000), "time_ms": elapsedMS,
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate normalized contest problem results: %w", err)
	}
	return nil
}
