package notificationcampaign

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"github.com/huynhanx03/judgify/internal/notification/domain"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

func TestCampaignStatsWorkflowCoalescesInteractionSignals(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	environment := suite.NewTestWorkflowEnvironment()
	environment.RegisterWorkflowWithOptions(CampaignStatsWorkflow, workflow.RegisterOptions{Name: CampaignStatsWorkflowName})
	activityCalls := 0
	environment.RegisterActivityWithOptions(
		func(context.Context, StatsRefresh) error {
			activityCalls++
			return nil
		},
		activity.RegisterOptions{Name: RefreshCampaignStatsActivity},
	)

	request := StatsRefresh{
		TenantID:   uuid.MustParse("00000000-0000-7000-8000-000000000101"),
		CampaignID: uuid.MustParse("00000000-0000-7000-8000-000000000102"),
	}
	environment.RegisterDelayedCallback(func() {
		environment.SignalWorkflow(CampaignStatsSignal, request)
	}, 100*time.Millisecond)
	environment.RegisterDelayedCallback(func() {
		environment.SignalWorkflow(CampaignStatsSignal, request)
	}, 200*time.Millisecond)

	environment.ExecuteWorkflow(CampaignStatsWorkflowName, request)

	require.True(t, environment.IsWorkflowCompleted())
	require.NoError(t, environment.GetWorkflowError())
	require.Equal(t, 1, activityCalls)
}

func TestRefreshStatsActivityRunsProjectionInCampaignTenant(t *testing.T) {
	tenantID := uuid.MustParse("00000000-0000-7000-8000-000000000201")
	campaignID := uuid.MustParse("00000000-0000-7000-8000-000000000202")
	now := time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC)
	repository := &campaignStatsRepository{}
	transactions := &campaignStatsUnitOfWork{}
	activities := Activities{
		Repository: repository, Transactions: transactions,
		Now: func() time.Time { return now },
	}

	err := activities.RefreshStats(context.Background(), StatsRefresh{
		TenantID: tenantID, CampaignID: campaignID,
	})

	require.NoError(t, err)
	require.True(t, transactions.ran)
	require.Equal(t, tenantID, repository.tenantID)
	require.Equal(t, campaignID, repository.campaignID)
	require.Equal(t, now, repository.refreshedAt)
}

type campaignStatsUnitOfWork struct{ ran bool }

func (unit *campaignStatsUnitOfWork) Within(ctx context.Context, run func(context.Context) error) error {
	unit.ran = true
	return run(ctx)
}

type campaignStatsRepository struct {
	ports.CampaignRepository
	tenantID    uuid.UUID
	campaignID  uuid.UUID
	refreshedAt time.Time
}

func (repository *campaignStatsRepository) RefreshStats(
	ctx context.Context,
	campaignID uuid.UUID,
	now time.Time,
) (domain.CampaignStats, error) {
	repository.tenantID, _ = tenantctx.RequireTenant(ctx)
	repository.campaignID = campaignID
	repository.refreshedAt = now
	return domain.CampaignStats{CampaignID: campaignID}, nil
}

var _ ports.CampaignRepository = (*campaignStatsRepository)(nil)
var _ platformtx.UnitOfWork = (*campaignStatsUnitOfWork)(nil)
