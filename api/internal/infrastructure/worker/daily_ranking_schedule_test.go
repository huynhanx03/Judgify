package worker

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	temporalmocks "go.temporal.io/sdk/mocks"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/huynhanx03/judgify/internal/application/workflow/dailyranking"
)

func TestEnsureDailyRankingScheduleCreatesVietnamDailySchedule(t *testing.T) {
	scheduleClient := temporalmocks.NewScheduleClient(t)
	var created client.ScheduleOptions
	scheduleClient.On("Create", mock.Anything, mock.Anything).
		Run(func(arguments mock.Arguments) {
			created = arguments.Get(1).(client.ScheduleOptions)
		}).Return(nil, nil).Once()

	temporalClient := temporalmocks.NewClient(t)
	temporalClient.On("ScheduleClient").Return(scheduleClient).Once()

	require.NoError(t, ensureDailyRankingSchedule(context.Background(), temporalClient, "cultivation"))
	require.Equal(t, dailyranking.ScheduleID, created.ID)
	require.Equal(t, []string{dailyranking.Cron}, created.Spec.CronExpressions)
	require.Equal(t, dailyranking.TimeZone, created.Spec.TimeZoneName)
	require.Equal(t, enums.SCHEDULE_OVERLAP_POLICY_SKIP, created.Overlap)
	require.Equal(t, 24*time.Hour, created.CatchupWindow)

	action, ok := created.Action.(*client.ScheduleWorkflowAction)
	require.True(t, ok)
	require.Equal(t, dailyranking.WorkflowName, action.Workflow)
	require.Equal(t, "cultivation", action.TaskQueue)
}

func TestEnsureDailyRankingScheduleRepairsDriftAndPreservesPausedState(t *testing.T) {
	pausedState := &client.ScheduleState{Paused: true, Note: "operator pause", LimitedActions: true, RemainingActions: 3}
	current := client.Schedule{
		Spec:   &client.ScheduleSpec{CronExpressions: []string{"0 4 * * *"}, TimeZoneName: "UTC"},
		Action: &client.ScheduleWorkflowAction{Workflow: "old-workflow", TaskQueue: "old-queue"},
		Policy: &client.SchedulePolicies{Overlap: enums.SCHEDULE_OVERLAP_POLICY_BUFFER_ONE},
		State:  pausedState,
	}

	handle := temporalmocks.NewScheduleHandle(t)
	handle.On("Update", mock.Anything, mock.Anything).
		Run(func(arguments mock.Arguments) {
			options := arguments.Get(1).(client.ScheduleUpdateOptions)
			update, err := options.DoUpdate(client.ScheduleUpdateInput{
				Description: client.ScheduleDescription{Schedule: current},
			})
			require.NoError(t, err)
			require.NotNil(t, update)
			require.NotNil(t, update.Schedule)
			require.Equal(t, pausedState, update.Schedule.State)
			require.Equal(t, []string{dailyranking.Cron}, update.Schedule.Spec.CronExpressions)
			require.Equal(t, dailyranking.TimeZone, update.Schedule.Spec.TimeZoneName)
			require.Equal(t, enums.SCHEDULE_OVERLAP_POLICY_SKIP, update.Schedule.Policy.Overlap)
			require.Equal(t, 24*time.Hour, update.Schedule.Policy.CatchupWindow)
			workflowAction, ok := update.Schedule.Action.(*client.ScheduleWorkflowAction)
			require.True(t, ok)
			require.Equal(t, dailyranking.WorkflowName, workflowAction.Workflow)
			require.Equal(t, "cultivation", workflowAction.TaskQueue)
		}).Return(nil).Once()

	scheduleClient := temporalmocks.NewScheduleClient(t)
	scheduleClient.On("Create", mock.Anything, mock.Anything).
		Return(nil, status.Error(codes.AlreadyExists, "schedule already exists")).Once()
	scheduleClient.On("GetHandle", mock.Anything, dailyranking.ScheduleID).Return(handle).Once()

	temporalClient := temporalmocks.NewClient(t)
	temporalClient.On("ScheduleClient").Return(scheduleClient).Once()

	require.NoError(t, ensureDailyRankingSchedule(context.Background(), temporalClient, "cultivation"))
}

func TestDailyRankingBootstrapTreatsAlreadyStartedAsIdempotent(t *testing.T) {
	temporalClient := temporalmocks.NewClient(t)
	temporalClient.On("ExecuteWorkflow", mock.Anything, mock.Anything, dailyranking.WorkflowName).
		Run(func(arguments mock.Arguments) {
			options := arguments.Get(1).(client.StartWorkflowOptions)
			require.True(t, strings.HasPrefix(options.ID, dailyranking.BootstrapID+"-"))
			day := strings.TrimPrefix(options.ID, dailyranking.BootstrapID+"-")
			_, err := time.Parse(time.DateOnly, day)
			require.NoError(t, err)
			require.Equal(t, "cultivation", options.TaskQueue)
			require.Equal(t, enums.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE_FAILED_ONLY, options.WorkflowIDReusePolicy)
			require.True(t, options.WorkflowExecutionErrorWhenAlreadyStarted)
		}).Return(nil, serviceerror.NewWorkflowExecutionAlreadyStarted("already started", "request", "run")).Once()

	require.NoError(t, startDailyRankingBootstrap(context.Background(), temporalClient, "cultivation"))
}
