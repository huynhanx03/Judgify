package dailyranking

import (
	"context"
	"strings"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	WorkflowName = "cultivation.daily-ranking.refresh.v1"
	ActivityName = "cultivation.daily-ranking.publish.v1"
	TaskQueue    = "judgify-ranking"
	ScheduleID   = "cultivation-daily-ranking"
	TimeZone     = "Asia/Ho_Chi_Minh"
	Cron         = "0 0 * * *"
	BootstrapID  = "cultivation-daily-ranking-bootstrap"
)

const (
	activityTimeout = 5 * time.Minute
	retryInterval   = 2 * time.Second
	retryMaximum    = time.Minute
	retryAttempts   = 5
)

// DailyRankingWorkflow publishes the seven boards from one consistent database snapshot.
// A bootstrap execution carries its target day in its stable workflow ID. This
// keeps the scheduled workflow contract argument-free and replay-compatible.
func DailyRankingWorkflow(ctx workflow.Context) error {
	options := workflow.ActivityOptions{
		StartToCloseTimeout: activityTimeout,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    retryInterval,
			BackoffCoefficient: 2,
			MaximumInterval:    retryMaximum,
			MaximumAttempts:    retryAttempts,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, options)
	localTime := workflow.Now(ctx).In(time.FixedZone("ICT", 7*60*60))
	scheduledDay := localTime.Format(time.DateOnly)
	bootstrapPrefix := BootstrapID + "-"
	workflowID := workflow.GetInfo(ctx).WorkflowExecution.ID
	if strings.HasPrefix(workflowID, bootstrapPrefix) {
		bootstrapDay := strings.TrimPrefix(workflowID, bootstrapPrefix)
		if _, err := time.Parse(time.DateOnly, bootstrapDay); err == nil {
			scheduledDay = bootstrapDay
		}
	}
	return workflow.ExecuteActivity(ctx, ActivityName, scheduledDay).Get(ctx, nil)
}

// Activities contains the persistence operation run by the Temporal worker.
type Activities struct {
	Repository ports.DailyRankingRepository
}

// Publish replaces the current top-ten snapshot if this scheduled day is newer.
func (activities Activities) Publish(ctx context.Context, scheduledDay string) error {
	return activities.Repository.Refresh(ctx, scheduledDay)
}
