package dailyranking

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

func TestDailyRankingWorkflowPublishesTheVietnamCalendarDay(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	environment := suite.NewTestWorkflowEnvironment()
	environment.SetStartTime(time.Date(2026, time.December, 4, 17, 5, 0, 0, time.UTC))
	environment.RegisterWorkflowWithOptions(DailyRankingWorkflow, workflow.RegisterOptions{Name: WorkflowName})
	environment.RegisterActivityWithOptions(
		func(context.Context, string) error { return nil },
		activity.RegisterOptions{Name: ActivityName},
	)

	var publishedDay string
	environment.OnActivity(ActivityName, mock.Anything, mock.Anything).
		Run(func(arguments mock.Arguments) {
			publishedDay = arguments.String(1)
		}).Return(nil).Once()
	environment.ExecuteWorkflow(WorkflowName)

	require.True(t, environment.IsWorkflowCompleted())
	require.NoError(t, environment.GetWorkflowError())
	require.Equal(t, "2026-12-05", publishedDay)
}
