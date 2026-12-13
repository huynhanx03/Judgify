// Package notificationcampaign owns the durable timer for a single broadcast.
package notificationcampaign

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/huynhanx03/judgify/internal/notification/contract"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const (
	TaskQueue               = "judgify-notification-campaign"
	WorkflowName            = "notification-campaign-schedule"
	LoadScheduleActivity    = "notification-campaign-load-schedule"
	PublishCampaignActivity = "notification-campaign-publish"
	ScheduleChangedSignal   = "notification-campaign-changed"
)

type Schedule struct {
	TenantID   uuid.UUID `json:"tenant_id"`
	CampaignID uuid.UUID `json:"campaign_id"`
	Version    int64     `json:"version"`
}

type State struct {
	Status       int8       `json:"status"`
	Version      int64      `json:"version"`
	ScheduledFor *time.Time `json:"scheduled_for,omitempty"`
}

func (schedule Schedule) Validate() error {
	return (contract.CampaignChanged{
		TenantID: schedule.TenantID, CampaignID: schedule.CampaignID, Version: schedule.Version,
	}).Validate()
}

func CampaignWorkflow(ctx workflow.Context, initial Schedule) error {
	if initial.Validate() != nil {
		return temporal.NewNonRetryableApplicationError("invalid campaign schedule", "InvalidSchedule", nil)
	}
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumInterval:    30 * time.Second,
			MaximumAttempts:    0,
		},
	})
	changes := workflow.GetSignalChannel(ctx, ScheduleChangedSignal)
	current := initial
	for {
		var change contract.CampaignChanged
		for changes.ReceiveAsync(&change) {
			if change.Validate() == nil && change.CampaignID == current.CampaignID && change.TenantID == current.TenantID && change.Version >= current.Version {
				current = Schedule{TenantID: change.TenantID, CampaignID: change.CampaignID, Version: change.Version}
			}
		}
		var state State
		if err := workflow.ExecuteActivity(ctx, LoadScheduleActivity, current).Get(ctx, &state); err != nil {
			return err
		}
		if state.Status != contract.CampaignStateScheduled {
			return nil
		}
		current.Version = state.Version
		if state.ScheduledFor != nil && state.ScheduledFor.After(workflow.Now(ctx)) {
			delay := state.ScheduledFor.Sub(workflow.Now(ctx))
			timer := workflow.NewTimer(ctx, delay)
			changed := false
			var next contract.CampaignChanged
			selector := workflow.NewSelector(ctx)
			selector.AddFuture(timer, func(workflow.Future) {})
			selector.AddReceive(changes, func(channel workflow.ReceiveChannel, _ bool) {
				channel.Receive(ctx, &next)
				changed = true
			})
			selector.Select(ctx)
			if changed && next.Validate() == nil && next.TenantID == current.TenantID &&
				next.CampaignID == current.CampaignID && next.Version >= current.Version {
				current.Version = next.Version
				continue
			}
		}
		var published bool
		if err := workflow.ExecuteActivity(ctx, PublishCampaignActivity, current).Get(ctx, &published); err != nil {
			return err
		}
		if published {
			return nil
		}
	}
}

type Activities struct {
	Repository   ports.CampaignRepository
	Transactions platformtx.UnitOfWork
	Now          func() time.Time
}

func (activities Activities) Load(ctx context.Context, schedule Schedule) (State, error) {
	if err := schedule.Validate(); err != nil {
		return State{}, err
	}
	tenantContext, err := tenantctx.WithTenantID(ctx, schedule.TenantID)
	if err != nil {
		return State{}, err
	}
	var state State
	err = activities.Transactions.Within(tenantContext, func(txCtx context.Context) error {
		view, getErr := activities.Repository.Get(txCtx, schedule.CampaignID)
		if getErr != nil {
			return getErr
		}
		state = State{
			Status: view.Campaign.Status, Version: view.Campaign.Version,
			ScheduledFor: view.Campaign.ScheduledFor,
		}
		return nil
	})
	return state, err
}

func (activities Activities) Publish(ctx context.Context, schedule Schedule) (bool, error) {
	if err := schedule.Validate(); err != nil {
		return false, err
	}
	tenantContext, err := tenantctx.WithTenantID(ctx, schedule.TenantID)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	if activities.Now != nil {
		now = activities.Now().UTC()
	}
	var published bool
	err = activities.Transactions.Within(tenantContext, func(txCtx context.Context) error {
		view, changed, publishErr := activities.Repository.Publish(txCtx, schedule.CampaignID, schedule.Version, now)
		if publishErr != nil {
			return publishErr
		}
		published = changed || view.Campaign.Status == contract.CampaignStatePublished
		return nil
	})
	return published, err
}

func Register(worker interface {
	RegisterWorkflowWithOptions(any, workflow.RegisterOptions)
	RegisterActivityWithOptions(any, activity.RegisterOptions)
}, activities Activities) {
	worker.RegisterWorkflowWithOptions(CampaignWorkflow, workflow.RegisterOptions{Name: WorkflowName})
	worker.RegisterActivityWithOptions(activities.Load, activity.RegisterOptions{Name: LoadScheduleActivity})
	worker.RegisterActivityWithOptions(activities.Publish, activity.RegisterOptions{Name: PublishCampaignActivity})
	worker.RegisterWorkflowWithOptions(CampaignStatsWorkflow, workflow.RegisterOptions{Name: CampaignStatsWorkflowName})
	worker.RegisterActivityWithOptions(activities.RefreshStats, activity.RegisterOptions{Name: RefreshCampaignStatsActivity})
}
