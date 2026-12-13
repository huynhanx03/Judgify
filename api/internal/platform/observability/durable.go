package observability

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	commonmetrics "github.com/huynhanx03/go-common/pkg/common/observability"

	contestcontract "github.com/huynhanx03/judgify/internal/contest/contract"
	"github.com/huynhanx03/judgify/internal/status"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

var judgeMetricStates = []string{"ready", "leased", "completed", "cancelled", "dead"}
var outboxMetricStates = []string{"pending", "leased", "published", "dead"}
var securityEmailMetricStates = []string{"pending", "leased", "sent", "dead", "cancelled"}
var campaignMetricStates = []string{"scheduled", "running", "paused", "completed", "cancelled", "failed"}
var operationMetricStates = []string{"scheduled", "running", "paused", "completed", "cancelled", "failed"}
var contestProjectionClasses = []string{"standing", "content", "notification", "lifecycle"}

const judgeDispatchStateQuery = `
SELECT run.created_at,
       CASE
         WHEN current_run.id IS NULL
           OR current_run.id <> run.id
           OR run.status_id = $1 THEN 'cancelled'
         WHEN run.status_id = $2 THEN 'dead'
         WHEN run.status_id BETWEEN $3 AND $4 THEN 'completed'
         WHEN run.status_id = $5 THEN 'leased'
         WHEN run.retry_at > clock_timestamp() THEN 'retry_wait'
         ELSE 'ready'
       END AS state
FROM submission_runs AS run
LEFT JOIN LATERAL (
    SELECT current.id
    FROM submission_runs AS current
    WHERE current.submission_id = run.submission_id
    ORDER BY current.run_number DESC
    LIMIT 1
) AS current_run ON TRUE`

// RegisterDurableAPICollectors installs finite PostgreSQL snapshots for the
// durable queues and projections owned by the API role.
func (metrics *Metrics) RegisterDurableAPICollectors(
	pool *sql.DB,
	operationKinds []string,
) error {
	registrations := []func() error{
		func() error { return metrics.RegisterJudgeDispatchCollector(pool) },
		func() error { return metrics.registerOutboxCollector(pool) },
		func() error { return metrics.registerSecurityEmailCollector(pool) },
		func() error { return metrics.registerCampaignCollector(pool) },
		func() error { return metrics.registerOperationCollector(pool, operationKinds) },
		func() error { return metrics.registerContestCollector(pool) },
	}
	for _, register := range registrations {
		if err := register(); err != nil {
			return err
		}
	}
	return nil
}

// RegisterJudgeDispatchCollector is shared by API and worker metric registries;
// both observe the same durable source of truth through their existing pool.
func (metrics *Metrics) RegisterJudgeDispatchCollector(pool *sql.DB) error {
	if pool == nil {
		return ErrInvalidMetrics
	}
	return metrics.RegisterCollector("judge-dispatch", CollectorFunc(func(ctx context.Context) error {
		counts := make(map[string]float64, len(judgeMetricStates))
		var oldest float64
		err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx,
				"SELECT state, COUNT(*) FROM ("+judgeDispatchStateQuery+") AS dispatch GROUP BY state",
				status.SubmissionCancelled,
				status.SubmissionSystemError,
				status.SubmissionAccepted,
				status.SubmissionSystemError,
				status.SubmissionJudging,
			)
			if err != nil {
				return err
			}
			for rows.Next() {
				var state string
				var count int64
				if err := rows.Scan(&state, &count); err != nil {
					_ = rows.Close()
					return err
				}
				switch state {
				case "ready", "retry_wait":
					counts["ready"] += float64(count)
				case "leased":
					counts["leased"] += float64(count)
				case "completed":
					counts["completed"] += float64(count)
				case "cancelled", "dead":
					counts[state] += float64(count)
				}
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			if err := rows.Close(); err != nil {
				return err
			}
			if err := tx.QueryRowContext(ctx,
				"SELECT COALESCE(MAX(GREATEST(EXTRACT(EPOCH FROM (clock_timestamp() - created_at)), 0)), 0)::double precision FROM ("+judgeDispatchStateQuery+") AS dispatch WHERE state IN ('ready', 'retry_wait')",
				status.SubmissionCancelled,
				status.SubmissionSystemError,
				status.SubmissionAccepted,
				status.SubmissionSystemError,
				status.SubmissionJudging,
			).Scan(&oldest); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
		var failures []error
		for _, state := range judgeMetricStates {
			failures = appendMetricError(failures, metrics.Set(ctx, MetricJudgeDispatches, counts[state], commonmetrics.Labels{"state": state}))
		}
		failures = appendMetricError(failures, metrics.Set(ctx, MetricJudgeOldestPending, oldest, nil))
		return errors.Join(failures...)
	}))
}

// RegisterSolveRewardDeliveryCollectors installs the worker-owned durable
// boundary snapshots. Queries are fixed to the code-owned solve destination;
// no configured topic, group, event, or aggregate identity becomes a label.
func (metrics *Metrics) RegisterSolveRewardDeliveryCollectors(
	pool *sql.DB,
) error {
	if pool == nil {
		return ErrInvalidMetrics
	}
	registrations := []struct {
		name    string
		collect Collector
	}{
		{
			name: "solve-reward-outbox-state",
			collect: CollectorFunc(func(ctx context.Context) error {
				counts := make(map[string]float64, len(outboxMetricStates))
				var oldest float64
				err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
					rows, err := tx.QueryContext(ctx, `
					SELECT state, COUNT(*)
					FROM outbox_events
					WHERE event_type = $1
					GROUP BY state`,
						submissioncontract.EventProblemSolveStatusChangedV1,
					)
					if err != nil {
						return err
					}
					for rows.Next() {
						var state string
						var count int64
						if err := rows.Scan(&state, &count); err != nil {
							_ = rows.Close()
							return err
						}
						counts[state] = float64(count)
					}
					if err := rows.Err(); err != nil {
						_ = rows.Close()
						return err
					}
					if err := rows.Close(); err != nil {
						return err
					}
					var oldest float64
					if err := tx.QueryRowContext(ctx, `
					SELECT COALESCE(MAX(GREATEST(EXTRACT(EPOCH FROM (
						CURRENT_TIMESTAMP - occurred_at
					)), 0)), 0)::double precision
					FROM outbox_events
					WHERE event_type = $1
					  AND state = 'pending'
					  AND next_attempt_at <= CURRENT_TIMESTAMP`,
						submissioncontract.EventProblemSolveStatusChangedV1,
					).Scan(&oldest); err != nil {
						return err
					}
					return nil
				})
				if err != nil {
					return err
				}
				var failures []error
				for _, state := range outboxMetricStates {
					failures = appendMetricError(failures, metrics.Set(
						ctx,
						MetricOutboxEvents,
						counts[state],
						commonmetrics.Labels{"state": state},
					))
				}
				failures = appendMetricError(failures, metrics.Set(
					ctx,
					MetricOutboxOldestPending,
					oldest,
					nil,
				))
				return errors.Join(failures...)
			}),
		},
		{
			name: "solve-reward-reconciliation-lag",
			collect: CollectorFunc(func(ctx context.Context) error {
				var lag float64
				if err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
					return tx.QueryRowContext(ctx, `
					SELECT COALESCE(MAX(GREATEST(EXTRACT(EPOCH FROM (
						CURRENT_TIMESTAMP - event.occurred_at
					)), 0)), 0)::double precision
					FROM outbox_events AS event
					WHERE event.event_type = 'problem.solve_status_changed.v1'
					  AND event.aggregate_type = 'user_problem_solve'
					  AND event.payload IS NOT NULL
					  AND NOT EXISTS (
						SELECT 1
						FROM solve_reward_cursors AS cursor
						WHERE cursor.solve_id = event.aggregate_id
						  AND cursor.last_applied_version >= event.aggregate_version
					)`,
					).Scan(&lag)
				}); err != nil {
					return err
				}
				return metrics.Set(ctx, MetricOutboxReplayLag, lag, nil)
			}),
		},
	}
	for _, registration := range registrations {
		if err := metrics.RegisterCollector(
			registration.name,
			registration.collect,
		); err != nil {
			return err
		}
	}
	return nil
}

func (metrics *Metrics) registerOutboxCollector(pool *sql.DB) error {
	if pool == nil {
		return ErrInvalidMetrics
	}
	return metrics.RegisterCollector("outbox-state", CollectorFunc(func(ctx context.Context) error {
		var counts map[string]float64
		var oldest float64
		err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
			var err error
			counts, err = groupedCounts(ctx, tx, `SELECT state, COUNT(*) FROM outbox_events GROUP BY state`)
			if err != nil {
				return err
			}
			return tx.QueryRowContext(ctx, `
			SELECT COALESCE(MAX(GREATEST(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - occurred_at)), 0)), 0)::double precision
			FROM outbox_events
			WHERE state = 'pending' AND next_attempt_at <= CURRENT_TIMESTAMP`).Scan(&oldest)
		})
		if err != nil {
			return err
		}
		var failures []error
		for _, state := range outboxMetricStates {
			failures = appendMetricError(failures, metrics.Set(ctx, MetricOutboxEvents, counts[state], commonmetrics.Labels{"state": state}))
		}
		failures = appendMetricError(failures, metrics.Set(ctx, MetricOutboxOldestPending, oldest, nil))
		return errors.Join(failures...)
	}))
}

func (metrics *Metrics) registerSecurityEmailCollector(pool *sql.DB) error {
	if pool == nil {
		return ErrInvalidMetrics
	}
	return metrics.RegisterCollector("security-email-state", CollectorFunc(func(ctx context.Context) error {
		var stored map[string]float64
		var oldest float64
		err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
			var err error
			stored, err = groupedCounts(ctx, tx, `
				SELECT state, COUNT(*) FROM outbox_events
				WHERE event_type IN (
					'identity.security_email.password_reset.v1',
					'identity.security_email.recovery_contact_verification.v1'
				) GROUP BY state`)
			if err != nil {
				return err
			}
			return tx.QueryRowContext(ctx, `
			SELECT COALESCE(MAX(GREATEST(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - created_at)), 0)), 0)::double precision
			FROM outbox_events
			WHERE event_type IN (
				'identity.security_email.password_reset.v1',
				'identity.security_email.recovery_contact_verification.v1'
			) AND state = 'pending' AND next_attempt_at <= CURRENT_TIMESTAMP`).Scan(&oldest)
		})
		if err != nil {
			return err
		}
		counts := map[string]float64{
			"pending":   stored["pending"],
			"leased":    stored["leased"],
			"sent":      stored["published"],
			"dead":      stored["dead"],
			"cancelled": stored["cancelled"],
		}
		var failures []error
		for _, state := range securityEmailMetricStates {
			failures = appendMetricError(failures, metrics.Set(ctx, MetricSecurityEmailJobs, counts[state], commonmetrics.Labels{"state": state}))
		}
		failures = appendMetricError(failures, metrics.Set(ctx, MetricSecurityEmailOldestPending, oldest, nil))
		return errors.Join(failures...)
	}))
}

func (metrics *Metrics) registerCampaignCollector(pool *sql.DB) error {
	if pool == nil {
		return ErrInvalidMetrics
	}
	return metrics.RegisterCollector("notification-campaign-state", CollectorFunc(func(ctx context.Context) error {
		var counts map[string]float64
		err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
			var err error
			counts, err = groupedCounts(ctx, tx, `
			SELECT CASE
				WHEN operation.status = 'paused' THEN 'paused'
				WHEN campaign.status = 'sending' THEN 'running'
				ELSE campaign.status
			END AS metric_state, COUNT(*)
			FROM notification_campaigns AS campaign
			LEFT JOIN operations AS operation ON operation.id = campaign.operation_id
			WHERE campaign.status <> 'draft'
			GROUP BY metric_state`)
			return err
		})
		if err != nil {
			return err
		}
		var failures []error
		for _, state := range campaignMetricStates {
			failures = appendMetricError(failures, metrics.Set(ctx, MetricCampaignOperations, counts[state], commonmetrics.Labels{"state": state}))
		}
		return errors.Join(failures...)
	}))
}

func (metrics *Metrics) registerOperationCollector(pool *sql.DB, operationKinds []string) error {
	if pool == nil || len(operationKinds) == 0 || len(operationKinds) > 31 {
		return ErrInvalidMetrics
	}
	allowed := make(map[string]struct{}, len(operationKinds))
	frozenKinds := make([]string, 0, len(operationKinds))
	for _, kind := range operationKinds {
		if _, duplicate := allowed[kind]; duplicate || kind == "other" || !safeOperationKind(kind) {
			return ErrInvalidMetrics
		}
		allowed[kind] = struct{}{}
		frozenKinds = append(frozenKinds, kind)
	}
	sort.Strings(frozenKinds)
	placeholders := make([]string, len(frozenKinds))
	arguments := make([]any, len(frozenKinds))
	for index, kind := range frozenKinds {
		placeholders[index] = "$" + strconv.Itoa(index+1)
		arguments[index] = kind
	}
	// Fold both dimensions inside PostgreSQL. The result is bounded by
	// (registered kinds + other) * six states even if legacy rows contain
	// arbitrary kind or status values.
	query := `
		SELECT
			CASE WHEN kind IN (` + strings.Join(placeholders, ", ") + `) THEN kind ELSE 'other' END AS metric_kind,
			CASE WHEN status = 'pending' THEN 'scheduled' ELSE status END AS metric_state,
			COUNT(*)
		FROM operations
		WHERE status IN ('pending', 'running', 'paused', 'completed', 'cancelled', 'failed')
		GROUP BY 1, 2`
	frozenKinds = append(frozenKinds, "other")
	return metrics.RegisterCollector("operation-state", CollectorFunc(func(ctx context.Context) error {
		counts := make(map[string]map[string]float64, len(frozenKinds))
		err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, query, arguments...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var kind, state string
				var count int64
				if err := rows.Scan(&kind, &state, &count); err != nil {
					_ = rows.Close()
					return err
				}
				if _, known := allowed[kind]; !known {
					kind = "other"
				}
				if state == "pending" {
					state = "scheduled"
				}
				if !contains(operationMetricStates, state) {
					continue
				}
				if counts[kind] == nil {
					counts[kind] = make(map[string]float64, len(operationMetricStates))
				}
				counts[kind][state] += float64(count)
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			if err := rows.Close(); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
		var failures []error
		for _, kind := range frozenKinds {
			for _, state := range operationMetricStates {
				failures = appendMetricError(failures, metrics.Set(ctx, MetricOperations, counts[kind][state], commonmetrics.Labels{
					"kind": kind, "state": state,
				}))
			}
		}
		return errors.Join(failures...)
	}))
}

func safeOperationKind(kind string) bool {
	if len(kind) == 0 || len(kind) > 128 || kind[0] < 'a' || kind[0] > 'z' {
		return false
	}
	for index := 1; index < len(kind); index++ {
		character := kind[index]
		if (character >= 'a' && character <= 'z') ||
			(character >= '0' && character <= '9') ||
			character == '.' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func (metrics *Metrics) registerContestCollector(pool *sql.DB) error {
	if pool == nil {
		return ErrInvalidMetrics
	}
	return metrics.RegisterCollector("contest-projection-state", CollectorFunc(func(ctx context.Context) error {
		lag := make(map[string]float64, len(contestProjectionClasses))
		err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, `
			SELECT CASE
				WHEN event_type = $1 THEN 'standing'
				WHEN event_type IN (
					$2, $3, $4, $5, $6, $7
				) THEN 'content'
				WHEN event_type IN (
					$8, $9, $10, $11
				) THEN 'notification'
				WHEN event_type = $12 THEN 'lifecycle'
			END AS projection,
			MAX(GREATEST(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - occurred_at)), 0))::double precision
			FROM outbox_events
			WHERE state IN ('pending', 'leased') AND event_type IN (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
			)
			GROUP BY projection`,
				submissioncontract.EventSubmissionRunCompletedV1,
				contestcontract.EventAnnouncementPublishedV1,
				contestcontract.EventAnnouncementWithdrawnV1,
				contestcontract.EventClarificationSubmittedV1,
				contestcontract.EventClarificationAnsweredV1,
				contestcontract.EventClarificationClosedV1,
				contestcontract.EventClarificationWithdrawnV1,
				contestcontract.EventRegistrationChangedV1,
				contestcontract.EventRatingCalculatedV1,
				contestcontract.EventRatingSkippedV1,
				contestcontract.EventRatingProjectionActivatedV1,
				contestcontract.EventLifecycleChangedV1,
			)
			if err != nil {
				return err
			}
			for rows.Next() {
				var projection string
				var seconds float64
				if err := rows.Scan(&projection, &seconds); err != nil {
					_ = rows.Close()
					return err
				}
				if contains(contestProjectionClasses, projection) {
					lag[projection] = seconds
				}
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			if err := rows.Close(); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
		var lifecycleLag float64
		var ratingLag float64
		if err := withMetricsScope(ctx, pool, func(tx *sql.Tx) error {
			if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(MAX(GREATEST(EXTRACT(EPOCH FROM (
				CURRENT_TIMESTAMP - CASE WHEN status = 'upcoming' THEN start_time ELSE end_time END
			)), 0)), 0)::double precision
			FROM contests
			WHERE deleted_at IS NULL AND (
				(status = 'upcoming' AND start_time <= CURRENT_TIMESTAMP) OR
			(status = 'running' AND end_time <= CURRENT_TIMESTAMP)
			)`).Scan(&lifecycleLag); err != nil {
				return err
			}
			return tx.QueryRowContext(ctx, `
			SELECT COALESCE(MAX(GREATEST(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - COALESCE(ended_at, end_time))), 0)), 0)::double precision
			FROM contests
			WHERE deleted_at IS NULL AND status = 'ended' AND rated = true AND rating_completed_at IS NULL`).Scan(&ratingLag)
		}); err != nil {
			return err
		}
		if lifecycleLag > lag["lifecycle"] {
			lag["lifecycle"] = lifecycleLag
		}
		var failures []error
		for _, projection := range contestProjectionClasses {
			failures = appendMetricError(failures, metrics.Set(ctx, MetricContestProjectionLag, lag[projection], commonmetrics.Labels{"projection": projection}))
		}
		failures = appendMetricError(failures, metrics.Set(ctx, MetricContestRatingLag, ratingLag, nil))
		return errors.Join(failures...)
	}))
}

type queryContexter interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func groupedCounts(ctx context.Context, queryer queryContexter, query string) (map[string]float64, error) {
	rows, err := queryer.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	counts := make(map[string]float64)
	for rows.Next() {
		var state string
		var count int64
		if err := rows.Scan(&state, &count); err != nil {
			return nil, err
		}
		counts[state] = float64(count)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, rows.Close()
}

// withMetricsScope binds an all-tenant read scope only around fixed, code-owned
// aggregate queries. It does not expose tenant rows to request handlers.
func withMetricsScope(ctx context.Context, pool *sql.DB, fn func(*sql.Tx) error) error {
	if pool == nil || fn == nil {
		return ErrInvalidMetrics
	}
	tx, err := pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindAllSQLScope(ctx, tx); err != nil {
		return err
	}
	for _, statement := range []string{
		"SELECT pg_catalog.set_config('app.outbox_worker', 'on', true)",
		"SELECT pg_catalog.set_config('app.operation_worker', 'on', true)",
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func appendMetricError(failures []error, err error) []error {
	if err != nil {
		return append(failures, err)
	}
	return failures
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func ageSeconds(now time.Time, since time.Time) float64 {
	if since.IsZero() || now.Before(since) {
		return 0
	}
	return now.Sub(since).Seconds()
}
