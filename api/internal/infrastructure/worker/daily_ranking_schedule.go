package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/huynhanx03/judgify/internal/application/workflow/dailyranking"
)

const dailyRankingCatchupWindow = 24 * time.Hour

func ensureDailyRankingSchedule(ctx context.Context, temporalClient client.Client, taskQueue string) error {
	scheduleClient := temporalClient.ScheduleClient()
	options := client.ScheduleOptions{
		ID: dailyranking.ScheduleID,
		Spec: client.ScheduleSpec{
			CronExpressions: []string{dailyranking.Cron},
			TimeZoneName:    dailyranking.TimeZone,
		},
		Action: &client.ScheduleWorkflowAction{
			Workflow:  dailyranking.WorkflowName,
			TaskQueue: taskQueue,
		},
		Overlap:       enums.SCHEDULE_OVERLAP_POLICY_SKIP,
		CatchupWindow: dailyRankingCatchupWindow,
	}
	_, err := scheduleClient.Create(ctx, options)
	if err == nil {
		return nil
	}
	if status.Code(err) != codes.AlreadyExists {
		return fmt.Errorf("create daily ranking schedule: %w", err)
	}

	// Startup also repairs drift in a schedule created by an older binary.
	// Preserve its operational state (including an intentional pause), while
	// making the schedule definition match the current application contract.
	handle := scheduleClient.GetHandle(ctx, dailyranking.ScheduleID)
	if err := handle.Update(ctx, client.ScheduleUpdateOptions{
		DoUpdate: func(input client.ScheduleUpdateInput) (*client.ScheduleUpdate, error) {
			schedule := input.Description.Schedule
			schedule.Spec = &options.Spec
			schedule.Action = options.Action
			schedule.Policy = &client.SchedulePolicies{
				Overlap:        options.Overlap,
				CatchupWindow:  options.CatchupWindow,
				PauseOnFailure: options.PauseOnFailure,
			}
			return &client.ScheduleUpdate{Schedule: &schedule}, nil
		},
	}); err != nil {
		return fmt.Errorf("update daily ranking schedule: %w", err)
	}
	return nil
}

func startDailyRankingBootstrap(ctx context.Context, temporalClient client.Client, taskQueue string) error {
	localDay := time.Now().In(time.FixedZone("ICT", 7*60*60)).AddDate(0, 0, -1).Format(time.DateOnly)
	workflowID := dailyranking.BootstrapID + "-" + localDay
	_, err := temporalClient.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:                                       workflowID,
		TaskQueue:                                taskQueue,
		WorkflowIDReusePolicy:                    enums.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE_FAILED_ONLY,
		WorkflowExecutionErrorWhenAlreadyStarted: true,
	}, dailyranking.WorkflowName)
	var alreadyStarted *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(err, &alreadyStarted) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("start daily ranking bootstrap: %w", err)
	}
	return nil
}
