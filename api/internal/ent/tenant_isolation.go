package ent

import (
	"context"
	"errors"
	"fmt"

	"entgo.io/ent"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/contest"
	"github.com/huynhanx03/judgify/internal/ent/generate/contestratingrun"
	generatedintercept "github.com/huynhanx03/judgify/internal/ent/generate/intercept"
	"github.com/huynhanx03/judgify/internal/ent/generate/notificationcampaign"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

var ErrTenantScopeRequired = errors.New("tenant scope required for tenant-owned data")

var tenantOwnedTypes = map[string]struct{}{
	"ContentRenderArtifact": {},
	"ContentRenderSource":   {},
	"Contest":               {},
	"Material":              {},
	"NotificationCampaign":  {},
	"Operation":             {},
	"OperationBatch":        {},
	"Problem":               {},
	"RewardRuleRevision":    {},
}

// contestOwnedTypes inherit tenant ownership through contest_id. Their tables
// intentionally have no duplicate tenant_id column.
var contestOwnedTypes = map[string]struct{}{
	"ContestAnnouncement":    {},
	"ContestClarification":   {},
	"ContestContentCommand":  {},
	"ContestContentRevision": {},
	"ContestProblem":         {},
	"ContestProblemResult":   {},
	"ContestRatingRun":       {},
	"ContestRegistration":    {},
	"ContestStanding":        {},
	"RatingSequenceSlot":     {},
}

var contestRatingResultTypes = map[string]struct{}{"ContestRatingResult": {}}

var campaignOwnedTypes = map[string]struct{}{
	"NotificationCampaignVersion":     {},
	"NotificationCampaignInteraction": {},
	"NotificationCampaignStats":       {},
}

func installTenantIsolation(client *generate.Client) {
	client.Intercept(generatedintercept.Func(func(ctx context.Context, query generatedintercept.Query) error {
		if query.Type() == "Submission" {
			scope, ok := tenantctx.FromContext(ctx)
			if !ok {
				return ErrTenantScopeRequired
			}
			query.WhereP(func(selector *entsql.Selector) {
				submissionTenantPredicate(scope, selector)
			})
			return nil
		}
		if query.Type() == "CommandReceipt" {
			query.WhereP(func(selector *entsql.Selector) { commandReceiptTenantPredicate(ctx, selector) })
			return nil
		}
		if _, contestOwned := contestOwnedTypes[query.Type()]; contestOwned {
			scope, ok := tenantctx.FromContext(ctx)
			if !ok {
				return ErrTenantScopeRequired
			}
			query.WhereP(func(selector *entsql.Selector) {
				selector.Where(contestTenantPredicate(scope, selector))
			})
			return nil
		}
		if _, contestRatingResult := contestRatingResultTypes[query.Type()]; contestRatingResult {
			scope, ok := tenantctx.FromContext(ctx)
			if !ok {
				return ErrTenantScopeRequired
			}
			query.WhereP(func(selector *entsql.Selector) {
				selector.Where(contestRatingResultTenantPredicate(scope, selector))
			})
			return nil
		}
		if _, campaignOwned := campaignOwnedTypes[query.Type()]; campaignOwned {
			scope, ok := tenantctx.FromContext(ctx)
			if !ok {
				return ErrTenantScopeRequired
			}
			query.WhereP(func(selector *entsql.Selector) {
				selector.Where(campaignTenantPredicate(scope, selector))
			})
			return nil
		}
		if _, tenantOwned := tenantOwnedTypes[query.Type()]; !tenantOwned {
			return nil
		}
		scope, ok := tenantctx.FromContext(ctx)
		if !ok {
			return ErrTenantScopeRequired
		}
		ids := scope.TenantIDs()
		if scope.IsTenant() {
			id, _ := scope.TenantID()
			query.WhereP(func(s *entsql.Selector) { s.Where(entsql.EQ(s.C("tenant_id"), id)) })
			return nil
		}
		query.WhereP(func(s *entsql.Selector) { s.Where(entsql.In(s.C("tenant_id"), uuidValues(ids)...)) })
		return nil
	}))
	client.Use(func(next ent.Mutator) ent.Mutator {
		return ent.MutateFunc(func(ctx context.Context, mutation ent.Mutation) (ent.Value, error) {
			if mutation.Type() == "Submission" {
				return mutateSubmissionScope(ctx, mutation, next)
			}
			if mutation.Type() == "CommandReceipt" {
				return mutateCommandReceipt(ctx, mutation, next)
			}
			if _, contestOwned := contestOwnedTypes[mutation.Type()]; contestOwned {
				return mutateContestOwned(ctx, client, mutation, next)
			}
			if _, contestRatingResult := contestRatingResultTypes[mutation.Type()]; contestRatingResult {
				return mutateContestRatingResult(ctx, client, mutation, next)
			}
			if _, campaignOwned := campaignOwnedTypes[mutation.Type()]; campaignOwned {
				return mutateCampaignOwned(ctx, client, mutation, next)
			}
			if _, tenantOwned := tenantOwnedTypes[mutation.Type()]; !tenantOwned {
				return next.Mutate(ctx, mutation)
			}
			scope, ok := tenantctx.FromContext(ctx)
			if !ok || !scope.IsTenant() {
				return nil, ErrTenantScopeRequired
			}
			tenantID, _ := scope.TenantID()
			if mutation.Op().Is(ent.OpCreate) {
				if existing, exists := mutation.Field("tenant_id"); exists && existing != tenantID {
					return nil, fmt.Errorf("tenant-owned %s cannot be created for a different tenant", mutation.Type())
				}
				if err := mutation.SetField("tenant_id", tenantID); err != nil {
					return nil, fmt.Errorf("set tenant owner: %w", err)
				}
			} else {
				for _, changed := range mutation.Fields() {
					if changed == "tenant_id" {
						return nil, fmt.Errorf("tenant ownership is immutable")
					}
				}
				where, ok := mutation.(interface {
					WhereP(...func(*entsql.Selector))
				})
				if !ok {
					return nil, fmt.Errorf("tenant-owned %s mutation does not support scoped predicates", mutation.Type())
				}
				where.WhereP(func(s *entsql.Selector) { s.Where(entsql.EQ(s.C("tenant_id"), tenantID)) })
			}
			return next.Mutate(ctx, mutation)
		})
	})
}

func campaignTenantPredicate(scope tenantctx.Scope, selector *entsql.Selector) *entsql.Predicate {
	parent := entsql.Table("notification_campaigns").As("notification_campaign_scope")
	query := entsql.Select(parent.C("id")).From(parent).
		Where(entsql.ColumnsEQ(parent.C("id"), selector.C("campaign_id")))
	if scope.IsTenant() {
		id, _ := scope.TenantID()
		query.Where(entsql.EQ(parent.C("tenant_id"), id))
	} else {
		query.Where(entsql.In(parent.C("tenant_id"), uuidValues(scope.TenantIDs())...))
	}
	return entsql.Exists(query)
}

func mutateCampaignOwned(
	ctx context.Context,
	client *generate.Client,
	mutation ent.Mutation,
	next ent.Mutator,
) (ent.Value, error) {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok {
		return nil, ErrTenantScopeRequired
	}
	if mutation.Op().Is(ent.OpCreate) {
		fieldName := "campaign_id"
		value, exists := mutation.Field(fieldName)
		campaignID, valid := value.(uuid.UUID)
		if !exists || !valid || campaignID == uuid.Nil {
			return nil, ErrTenantScopeRequired
		}
		readClient := client
		if tx := generate.TxFromContext(ctx); tx != nil {
			readClient = tx.Client()
		}
		owned, err := readClient.NotificationCampaign.Query().
			Where(notificationcampaign.IDEQ(campaignID)).Exist(ctx)
		if err != nil {
			return nil, err
		}
		if !owned {
			return nil, ErrTenantScopeRequired
		}
		return next.Mutate(ctx, mutation)
	}
	for _, changed := range mutation.Fields() {
		if changed == "campaign_id" || (mutation.Type() == "NotificationCampaignStats" && changed == "id") {
			return nil, ErrTenantScopeRequired
		}
	}
	where, ok := mutation.(interface {
		WhereP(...func(*entsql.Selector))
	})
	if !ok {
		return nil, fmt.Errorf("campaign-owned %s mutation does not support scoped predicates", mutation.Type())
	}
	where.WhereP(func(selector *entsql.Selector) {
		selector.Where(campaignTenantPredicate(scope, selector))
	})
	return next.Mutate(ctx, mutation)
}

func contestTenantPredicate(scope tenantctx.Scope, selector *entsql.Selector) *entsql.Predicate {
	parent := entsql.Table("contests").As("contest_tenant_scope")
	query := entsql.Select(parent.C("id")).From(parent).
		Where(entsql.ColumnsEQ(parent.C("id"), selector.C("contest_id")))
	if scope.IsTenant() {
		id, _ := scope.TenantID()
		query.Where(entsql.EQ(parent.C("tenant_id"), id))
	} else {
		query.Where(entsql.In(parent.C("tenant_id"), uuidValues(scope.TenantIDs())...))
	}
	return entsql.Exists(query)
}

func contestRatingResultTenantPredicate(scope tenantctx.Scope, selector *entsql.Selector) *entsql.Predicate {
	run := entsql.Table("contest_rating_runs").As("contest_rating_run_scope")
	parent := entsql.Table("contests").As("contest_tenant_scope")
	contests := entsql.Select(parent.C("id")).From(parent)
	if scope.IsTenant() {
		id, _ := scope.TenantID()
		contests.Where(entsql.EQ(parent.C("tenant_id"), id))
	} else {
		contests.Where(entsql.In(parent.C("tenant_id"), uuidValues(scope.TenantIDs())...))
	}
	runs := entsql.Select(run.C("id")).From(run).
		Where(entsql.ColumnsEQ(run.C("id"), selector.C("rating_run_id"))).
		Where(entsql.In(run.C("contest_id"), contests))
	return entsql.Exists(runs)
}

func mutateContestOwned(
	ctx context.Context,
	client *generate.Client,
	mutation ent.Mutation,
	next ent.Mutator,
) (ent.Value, error) {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok {
		return nil, ErrTenantScopeRequired
	}
	if mutation.Op().Is(ent.OpCreate) {
		value, exists := mutation.Field("contest_id")
		contestID, valid := value.(uuid.UUID)
		if !exists || !valid || contestID == uuid.Nil {
			return nil, ErrTenantScopeRequired
		}
		readClient := client
		if tx := generate.TxFromContext(ctx); tx != nil {
			readClient = tx.Client()
		}
		owned, err := readClient.Contest.Query().Where(contest.IDEQ(contestID)).Exist(ctx)
		if err != nil {
			return nil, err
		}
		if !owned {
			return nil, ErrTenantScopeRequired
		}
		return next.Mutate(ctx, mutation)
	}
	for _, changed := range mutation.Fields() {
		if changed == "contest_id" {
			return nil, ErrTenantScopeRequired
		}
	}
	where, ok := mutation.(interface {
		WhereP(...func(*entsql.Selector))
	})
	if !ok {
		return nil, fmt.Errorf("contest-owned %s mutation does not support scoped predicates", mutation.Type())
	}
	where.WhereP(func(selector *entsql.Selector) {
		selector.Where(contestTenantPredicate(scope, selector))
	})
	return next.Mutate(ctx, mutation)
}

func mutateContestRatingResult(
	ctx context.Context,
	client *generate.Client,
	mutation ent.Mutation,
	next ent.Mutator,
) (ent.Value, error) {
	if _, ok := tenantctx.FromContext(ctx); !ok {
		return nil, ErrTenantScopeRequired
	}
	if mutation.Op().Is(ent.OpCreate) {
		value, exists := mutation.Field("rating_run_id")
		runID, valid := value.(uuid.UUID)
		if !exists || !valid || runID == uuid.Nil {
			return nil, ErrTenantScopeRequired
		}
		readClient := client
		if tx := generate.TxFromContext(ctx); tx != nil {
			readClient = tx.Client()
		}
		owned, err := readClient.ContestRatingRun.Query().Where(contestratingrun.IDEQ(runID)).Exist(ctx)
		if err != nil {
			return nil, err
		}
		if !owned {
			return nil, ErrTenantScopeRequired
		}
		return next.Mutate(ctx, mutation)
	}
	for _, changed := range mutation.Fields() {
		if changed == "rating_run_id" {
			return nil, ErrTenantScopeRequired
		}
	}
	where, ok := mutation.(interface {
		WhereP(...func(*entsql.Selector))
	})
	if !ok {
		return nil, fmt.Errorf("contest rating result mutation does not support scoped predicates")
	}
	scope, _ := tenantctx.FromContext(ctx)
	where.WhereP(func(selector *entsql.Selector) {
		selector.Where(contestRatingResultTenantPredicate(scope, selector))
	})
	return next.Mutate(ctx, mutation)
}

func submissionTenantPredicate(scope tenantctx.Scope, selector *entsql.Selector) {
	problem := entsql.Table("problems").As("submission_scope_problem")
	tenantPredicate := entsql.In(problem.C("tenant_id"), uuidValues(scope.TenantIDs())...)
	if scope.IsTenant() {
		tenantID, _ := scope.TenantID()
		tenantPredicate = entsql.EQ(problem.C("tenant_id"), tenantID)
	}
	problemQuery := entsql.Select(problem.C("id")).From(problem).Where(entsql.And(
		entsql.ColumnsEQ(selector.C("problem_id"), problem.C("id")),
		tenantPredicate,
	))
	selector.Where(entsql.Exists(problemQuery))
}

func mutateSubmissionScope(
	ctx context.Context,
	mutation ent.Mutation,
	next ent.Mutator,
) (ent.Value, error) {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok {
		return nil, ErrTenantScopeRequired
	}
	if mutation.Op().Is(ent.OpCreate) {
		return nil, errors.New("submissions must be created through submission intake")
	}
	for _, changed := range mutation.Fields() {
		if changed == "problem_id" {
			return nil, errors.New("submission problem ownership is immutable")
		}
	}
	where, ok := mutation.(interface {
		WhereP(...func(*entsql.Selector))
	})
	if !ok {
		return nil, errors.New("submission mutation does not support scoped predicates")
	}
	where.WhereP(func(selector *entsql.Selector) {
		submissionTenantPredicate(scope, selector)
	})
	return next.Mutate(ctx, mutation)
}

func commandReceiptTenantPredicate(ctx context.Context, selector *entsql.Selector) {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok {
		selector.Where(entsql.IsNull(selector.C("tenant_id")))
		return
	}
	if scope.IsTenant() {
		tenantID, _ := scope.TenantID()
		selector.Where(entsql.Or(
			entsql.IsNull(selector.C("tenant_id")),
			entsql.EQ(selector.C("tenant_id"), tenantID),
		))
		return
	}
	selector.Where(entsql.Or(
		entsql.IsNull(selector.C("tenant_id")),
		entsql.In(selector.C("tenant_id"), uuidValues(scope.TenantIDs())...),
	))
}

func mutateCommandReceipt(ctx context.Context, mutation ent.Mutation, next ent.Mutator) (ent.Value, error) {
	if mutation.Op().Is(ent.OpCreate) {
		typeValue, exists := mutation.Field("receipt_type")
		if !exists {
			return nil, errors.New("command receipt type required")
		}
		receiptType := fmt.Sprint(typeValue)
		if receiptType != "operation.control.v1" && receiptType != "material.command.v1" {
			if tenantID, hasTenant := commandReceiptTenantID(mutation); hasTenant && tenantID != uuid.Nil {
				return nil, errors.New("global command receipt cannot have a tenant")
			}
			return next.Mutate(ctx, mutation)
		}
		scope, ok := tenantctx.FromContext(ctx)
		if !ok || !scope.IsTenant() {
			return nil, ErrTenantScopeRequired
		}
		tenantID, _ := scope.TenantID()
		if existing, hasTenant := commandReceiptTenantID(mutation); hasTenant && existing != uuid.Nil && existing != tenantID {
			return nil, errors.New("tenant-owned command receipt cannot be created for a different tenant")
		}
		if err := mutation.SetField("tenant_id", tenantID); err != nil {
			return nil, fmt.Errorf("set command receipt tenant: %w", err)
		}
		return next.Mutate(ctx, mutation)
	}
	for _, field := range mutation.Fields() {
		if field == "tenant_id" || field == "receipt_type" {
			return nil, errors.New("command receipt scope is immutable")
		}
	}
	where, ok := mutation.(interface {
		WhereP(...func(*entsql.Selector))
	})
	if !ok {
		return nil, errors.New("command receipt mutation does not support scoped predicates")
	}
	where.WhereP(func(selector *entsql.Selector) {
		commandReceiptTenantPredicate(ctx, selector)
	})
	return next.Mutate(ctx, mutation)
}

func commandReceiptTenantID(mutation ent.Mutation) (uuid.UUID, bool) {
	value, exists := mutation.Field("tenant_id")
	if !exists || value == nil {
		return uuid.Nil, exists
	}
	switch tenantID := value.(type) {
	case uuid.UUID:
		return tenantID, true
	case *uuid.UUID:
		if tenantID == nil {
			return uuid.Nil, true
		}
		return *tenantID, true
	default:
		return uuid.Nil, false
	}
}

func uuidValues(ids []uuid.UUID) []any {
	values := make([]any, len(ids))
	for i, id := range ids {
		values[i] = id
	}
	return values
}
