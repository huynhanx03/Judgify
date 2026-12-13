package notificationcampaign

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/huynhanx03/judgify/internal/notification/contract"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const (
	CampaignStatsWorkflowName    = "notification-campaign-stats"
	RefreshCampaignStatsActivity = "notification-campaign-refresh-stats"
	CampaignStatsSignal          = "notification-campaign-interaction-recorded"
	statsQuietPeriod             = time.Second
	statsMaximumBatchWindow      = 5 * time.Second
)

// StatsRefresh identifies the tenant-owned campaign whose interaction
// projection must be rebuilt.
type StatsRefresh struct {
	TenantID   uuid.UUID `json:"tenant_id"`
	CampaignID uuid.UUID `json:"campaign_id"`
}

func (request StatsRefresh) Validate() error {
	return (contract.CampaignInteractionRecorded{
		TenantID: request.TenantID, CampaignID: request.CampaignID,
	}).Validate()
}

// CampaignStatsWorkflow coalesces frequent interaction events and rebuilds
// the absolute projection at least once per maximum batch window.
func CampaignStatsWorkflow(ctx workflow.Context, initial StatsRefresh) error {
	if initial.Validate() != nil {
		return temporal.NewNonRetryableApplicationError("invalid campaign stats refresh", "InvalidStatsRefresh", nil)
	}
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval: time.Second, BackoffCoefficient: 2,
			MaximumInterval: 30 * time.Second, MaximumAttempts: 0,
		},
	})
	signals := workflow.GetSignalChannel(ctx, CampaignStatsSignal)
	current := initial
	for {
		startedAt := workflow.Now(ctx)
		quietUntil := startedAt.Add(statsQuietPeriod)
		maximumUntil := startedAt.Add(statsMaximumBatchWindow)
		for {
			now := workflow.Now(ctx)
			deadline := quietUntil
			if maximumUntil.Before(deadline) {
				deadline = maximumUntil
			}
			timerContext, cancelTimer := workflow.WithCancel(ctx)
			timer := workflow.NewTimer(timerContext, deadline.Sub(now))
			received := false
			var next StatsRefresh
			selector := workflow.NewSelector(ctx)
			selector.AddFuture(timer, func(workflow.Future) {})
			selector.AddReceive(signals, func(channel workflow.ReceiveChannel, _ bool) {
				channel.Receive(ctx, &next)
				received = true
			})
			selector.Select(ctx)
			cancelTimer()
			if !received {
				break
			}
			if next.Validate() == nil && next.TenantID == current.TenantID && next.CampaignID == current.CampaignID {
				current = next
			}
			quietUntil = workflow.Now(ctx).Add(statsQuietPeriod)
			if maximumUntil.Before(quietUntil) {
				quietUntil = maximumUntil
			}
		}
		if err := workflow.ExecuteActivity(ctx, RefreshCampaignStatsActivity, current).Get(ctx, nil); err != nil {
			return err
		}
		pending := false
		var next StatsRefresh
		for signals.ReceiveAsync(&next) {
			if next.Validate() == nil && next.TenantID == current.TenantID && next.CampaignID == current.CampaignID {
				current = next
				pending = true
			}
		}
		if !pending {
			return nil
		}
	}
}

func (activities Activities) RefreshStats(ctx context.Context, request StatsRefresh) error {
	if err := request.Validate(); err != nil {
		return err
	}
	tenantContext, err := tenantctx.WithTenantID(ctx, request.TenantID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if activities.Now != nil {
		now = activities.Now().UTC()
	}
	return activities.Transactions.Within(tenantContext, func(txCtx context.Context) error {
		_, err := activities.Repository.RefreshStats(txCtx, request.CampaignID, now)
		return err
	})
}
