package contestlifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	contestcontract "github.com/huynhanx03/judgify/internal/contest/contract"
	contestdomain "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const (
	WorkflowName       = "contest.lifecycle.v1"
	LoadActivityName   = "contest.lifecycle.load.v1"
	ApplyActivityName  = "contest.lifecycle.apply.v1"
	SettleActivityName = "contest.rating.settle.v1"
	ChangedSignal      = "contest.lifecycle.changed.v1"
	TaskQueue          = "judgify-contests"
	activityTimeout    = time.Minute
	settlementRetry    = 30 * time.Second
	maximumWorkflowRun = 100
	systemReason       = "automatic schedule transition"
)

type Input struct {
	TenantID  uuid.UUID `json:"tenant_id"`
	ContestID uuid.UUID `json:"contest_id"`
}

type Snapshot struct {
	State     contestdomain.ContestState `json:"state"`
	StartTime time.Time                  `json:"start_time"`
	EndTime   time.Time                  `json:"end_time"`
	Version   int64                      `json:"version"`
	Rated     bool                       `json:"rated"`
}

type Activities struct {
	Contests  ports.ContestRepository
	Lifecycle ports.LifecycleService
	Ratings   ports.RatingService
}

func Register(registrar interface {
	RegisterWorkflowWithOptions(any, workflow.RegisterOptions)
	RegisterActivityWithOptions(any, activity.RegisterOptions)
}, activities Activities) {
	registrar.RegisterWorkflowWithOptions(Workflow, workflow.RegisterOptions{Name: WorkflowName})
	registrar.RegisterActivityWithOptions(activities.Load, activity.RegisterOptions{Name: LoadActivityName})
	registrar.RegisterActivityWithOptions(activities.Apply, activity.RegisterOptions{Name: ApplyActivityName})
	registrar.RegisterActivityWithOptions(activities.Settle, activity.RegisterOptions{Name: SettleActivityName})
}

func Workflow(ctx workflow.Context, input Input) error {
	if input.TenantID == uuid.Nil || input.ContestID == uuid.Nil {
		return temporal.NewNonRetryableApplicationError("invalid contest lifecycle input", "invalid_input", nil)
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
		if !snapshot.State.Valid() {
			return nil
		}
		now := workflow.Now(ctx)
		switch snapshot.State {
		case contestdomain.ContestUpcoming:
			if !snapshot.EndTime.After(now) {
				if err := workflow.ExecuteActivity(ctx, ApplyActivityName, input, contestdomain.ContestEnded).Get(ctx, nil); err != nil {
					return err
				}
				continue
			}
			if snapshot.StartTime.After(now) {
				waitForChangeOrTimer(ctx, wake, snapshot.StartTime.Sub(now))
				continue
			}
			if err := workflow.ExecuteActivity(ctx, ApplyActivityName, input, contestdomain.ContestRunning).Get(ctx, nil); err != nil {
				return err
			}
		case contestdomain.ContestRunning:
			if snapshot.EndTime.After(now) {
				waitForChangeOrTimer(ctx, wake, snapshot.EndTime.Sub(now))
				continue
			}
			if err := workflow.ExecuteActivity(ctx, ApplyActivityName, input, contestdomain.ContestEnded).Get(ctx, nil); err != nil {
				return err
			}
		case contestdomain.ContestEnded:
			if !snapshot.Rated {
				return nil
			}
			var settled bool
			if err := workflow.ExecuteActivity(ctx, SettleActivityName, input).Get(ctx, &settled); err != nil {
				return err
			}
			if settled {
				return nil
			}
			waitForChangeOrTimer(ctx, wake, settlementRetry)
		default:
			return nil
		}
	}
	return workflow.NewContinueAsNewError(ctx, Workflow, input)
}

func (activities Activities) Load(ctx context.Context, input Input) (Snapshot, error) {
	if activities.Contests == nil || input.ContestID == uuid.Nil {
		return Snapshot{}, ports.ErrInvalidContestCommand
	}
	ctx, err := tenantContext(ctx, input.TenantID)
	if err != nil {
		return Snapshot{}, err
	}
	contest, err := activities.Contests.Get(ctx, input.ContestID)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{
		State: contest.EffectiveState(), StartTime: contest.StartTime.UTC(),
		EndTime: contest.EndTime.UTC(), Version: contest.Version, Rated: contest.Rated,
	}, nil
}

func (activities Activities) Apply(
	ctx context.Context,
	input Input,
	target contestdomain.ContestState,
) error {
	if activities.Contests == nil || activities.Lifecycle == nil ||
		input.ContestID == uuid.Nil || !target.Valid() {
		return ports.ErrInvalidContestCommand
	}
	ctx, err := tenantContext(ctx, input.TenantID)
	if err != nil {
		return err
	}
	contest, err := activities.Contests.Get(ctx, input.ContestID)
	if err != nil {
		return err
	}
	current := contest.EffectiveState()
	if current == target {
		return nil
	}
	if current == contestdomain.ContestDraft || current == contestdomain.ContestEnded ||
		current == contestdomain.ContestCancelled {
		return nil
	}
	commandID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf(
		"judgify/contest/system-transition/v1/%s/%s/%d",
		contest.ID, target, contest.Version,
	)))
	_, err = activities.Lifecycle.Transition(ctx, ports.TransitionCommand{
		ContestID: contest.ID, Target: target, ExpectedVersion: contest.Version,
		IdempotencyKey: commandID, System: true, Reason: systemReason,
	})
	if errors.Is(err, contestdomain.ErrContestVersionConflict) {
		return nil
	}
	return err
}

func (activities Activities) Settle(ctx context.Context, input Input) (bool, error) {
	if activities.Contests == nil || activities.Ratings == nil || input.ContestID == uuid.Nil {
		return false, ports.ErrInvalidContestCommand
	}
	ctx, err := tenantContext(ctx, input.TenantID)
	if err != nil {
		return false, err
	}
	contest, err := activities.Contests.Get(ctx, input.ContestID)
	if err != nil {
		return false, err
	}
	if contest.EffectiveState() != contestdomain.ContestEnded || !contest.Rated || contest.RatingCompletedAt != nil {
		return true, nil
	}
	err = activities.Ratings.CalculateRating(ctx, input.ContestID)
	if errors.Is(err, ports.ErrRatingSequenceBlocked) || errors.Is(err, ports.ErrRatingSettlementNotReady) {
		return false, nil
	}
	return err == nil, err
}

func tenantContext(ctx context.Context, tenantID uuid.UUID) (context.Context, error) {
	return tenantctx.WithTenantID(ctx, tenantID)
}

func waitForChangeOrTimer(ctx workflow.Context, wake workflow.ReceiveChannel, delay time.Duration) {
	timer := workflow.NewTimer(ctx, delay)
	selector := workflow.NewSelector(ctx)
	selector.AddFuture(timer, func(future workflow.Future) {
		_ = future.Get(ctx, nil)
	})
	selector.AddReceive(wake, func(channel workflow.ReceiveChannel, _ bool) {
		var event contestcontract.LifecycleChangedV1
		channel.Receive(ctx, &event)
	})
	selector.Select(ctx)
}
