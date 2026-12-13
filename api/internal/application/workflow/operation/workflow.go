package operation

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	platformoperation "github.com/huynhanx03/judgify/internal/platform/operation"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const (
	WorkflowName       = "platform.operation.execute.v1"
	LoadActivityName   = "platform.operation.load.v1"
	BatchActivityName  = "platform.operation.batch.v1"
	ChangedSignal      = "platform.operation.changed.v1"
	TaskQueue          = "judgify-operations"
	maximumWorkflowRun = 100
	activityTimeout    = 2 * time.Minute
)

type Input struct {
	OperationID uuid.UUID  `json:"operation_id"`
	TenantID    *uuid.UUID `json:"tenant_id,omitempty"`
}

type Snapshot struct {
	Status      platformoperation.Status `json:"status"`
	AvailableAt time.Time                `json:"available_at"`
	LeaseUntil  *time.Time               `json:"lease_until,omitempty"`
}

type BatchProcessor interface {
	RunOnceFor(context.Context, uuid.UUID) (bool, error)
}

type Activities struct {
	Repository platformoperation.Repository
	Processor  BatchProcessor
}

// Register binds the durable operation controller to one Temporal task queue.
func Register(registrar interface {
	RegisterWorkflowWithOptions(any, workflow.RegisterOptions)
	RegisterActivityWithOptions(any, activity.RegisterOptions)
}, activities Activities) {
	registrar.RegisterWorkflowWithOptions(Workflow, workflow.RegisterOptions{Name: WorkflowName})
	registrar.RegisterActivityWithOptions(activities.Load, activity.RegisterOptions{Name: LoadActivityName})
	registrar.RegisterActivityWithOptions(activities.RunBatch, activity.RegisterOptions{Name: BatchActivityName})
}

func Workflow(ctx workflow.Context, input Input) error {
	if input.OperationID == uuid.Nil || input.TenantID != nil && *input.TenantID == uuid.Nil {
		return temporal.NewNonRetryableApplicationError("invalid operation workflow input", "invalid_input", nil)
	}
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: activityTimeout,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumInterval:    time.Minute,
		},
	})
	wake := workflow.GetSignalChannel(ctx, ChangedSignal)
	for run := 0; run < maximumWorkflowRun; run++ {
		var snapshot Snapshot
		if err := workflow.ExecuteActivity(ctx, LoadActivityName, input).Get(ctx, &snapshot); err != nil {
			return err
		}
		if terminal(snapshot.Status) {
			return nil
		}
		if delay := nextWake(snapshot, workflow.Now(ctx)); delay > 0 {
			waitForChangeOrTimer(ctx, wake, delay)
			continue
		}
		if err := workflow.ExecuteActivity(ctx, BatchActivityName, input).Get(ctx, nil); err != nil {
			return err
		}
	}
	return workflow.NewContinueAsNewError(ctx, Workflow, input)
}

func (activities Activities) Load(ctx context.Context, input Input) (Snapshot, error) {
	if activities.Repository == nil || input.OperationID == uuid.Nil {
		return Snapshot{}, platformoperation.ErrInvalidOperation
	}
	ctx, err := scopedContext(ctx, input.TenantID)
	if err != nil {
		return Snapshot{}, err
	}
	value, err := activities.Repository.Get(ctx, input.OperationID)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot := Snapshot{Status: value.Status, AvailableAt: value.AvailableAt.UTC()}
	if value.Lease != nil {
		leaseUntil := value.Lease.Until.UTC()
		snapshot.LeaseUntil = &leaseUntil
	}
	return snapshot, nil
}

func (activities Activities) RunBatch(ctx context.Context, input Input) error {
	if activities.Processor == nil || input.OperationID == uuid.Nil {
		return platformoperation.ErrInvalidOperation
	}
	ctx, err := scopedContext(ctx, input.TenantID)
	if err != nil {
		return err
	}
	_, err = activities.Processor.RunOnceFor(ctx, input.OperationID)
	return err
}

func scopedContext(ctx context.Context, tenantID *uuid.UUID) (context.Context, error) {
	if tenantID == nil {
		return tenantctx.WithoutScope(ctx), nil
	}
	return tenantctx.WithTenantID(ctx, *tenantID)
}

func terminal(status platformoperation.Status) bool {
	switch status {
	case platformoperation.StatusPaused, platformoperation.StatusCompleted,
		platformoperation.StatusFailed, platformoperation.StatusCancelled:
		return true
	default:
		return false
	}
}

func nextWake(snapshot Snapshot, now time.Time) time.Duration {
	wakeAt := snapshot.AvailableAt
	if snapshot.Status == platformoperation.StatusRunning && snapshot.LeaseUntil != nil {
		wakeAt = *snapshot.LeaseUntil
	}
	if !wakeAt.After(now) {
		return 0
	}
	return wakeAt.Sub(now)
}

func waitForChangeOrTimer(ctx workflow.Context, wake workflow.ReceiveChannel, delay time.Duration) {
	timer := workflow.NewTimer(ctx, delay)
	selector := workflow.NewSelector(ctx)
	selector.AddFuture(timer, func(future workflow.Future) {
		_ = future.Get(ctx, nil)
	})
	selector.AddReceive(wake, func(channel workflow.ReceiveChannel, _ bool) {
		var event platformoperation.ChangedV1
		channel.Receive(ctx, &event)
	})
	selector.Select(ctx)
}
