package usecase

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/notification/contract"
	"github.com/huynhanx03/judgify/internal/notification/domain"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/tenantctx"
	"github.com/stretchr/testify/require"
)

func TestRecordCampaignInteractionAppendsStatsEventOnlyForNewInteraction(t *testing.T) {
	tenantID := uuid.MustParse("00000000-0000-7000-8000-000000000101")
	campaignID := uuid.MustParse("00000000-0000-7000-8000-000000000102")
	userID := uuid.MustParse("00000000-0000-7000-8000-000000000103")
	eventID := uuid.MustParse("00000000-0000-7000-8000-000000000104")
	now := time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC)
	scope, err := tenantctx.Tenant(tenantID)
	require.NoError(t, err)
	ctx := tenantctx.WithContext(context.Background(), scope)

	repository := &interactionCampaignRepository{changed: true}
	transactions := interactionUnitOfWork{}
	outbox := &interactionOutbox{transactionKey: interactionTransactionKey{}}
	service := campaignService{
		repository: repository, transactions: transactions, outbox: outbox,
		now:   func() time.Time { return now },
		newID: func() (uuid.UUID, error) { return eventID, nil },
	}

	changed, err := service.RecordInteraction(ctx, userID, &contract.RecordCampaignInteractionRequest{
		CampaignID: campaignID,
		Type:       contract.CampaignInteractionView,
	})
	require.NoError(t, err)
	require.True(t, changed)
	require.Len(t, outbox.events, 1)
	require.True(t, outbox.inTransaction)
	event := outbox.events[0]
	require.Equal(t, contract.EventCampaignInteractionRecorded, event.Type)
	require.Equal(t, contract.CampaignInteractionAggregateType, event.AggregateType)
	require.Equal(t, eventID, event.AggregateID)
	require.EqualValues(t, 1, event.AggregateVersion)
	require.Equal(t, tenantID, event.TenantID)
	var payload contract.CampaignInteractionRecorded
	require.NoError(t, json.Unmarshal(event.Payload, &payload))
	require.Equal(t, contract.CampaignInteractionRecorded{TenantID: tenantID, CampaignID: campaignID}, payload)

	repository.changed = false
	changed, err = service.RecordInteraction(ctx, userID, &contract.RecordCampaignInteractionRequest{
		CampaignID: campaignID,
		Type:       contract.CampaignInteractionView,
	})
	require.NoError(t, err)
	require.False(t, changed)
	require.Len(t, outbox.events, 1)
}

type interactionTransactionKey struct{}

type interactionUnitOfWork struct{}

func (interactionUnitOfWork) Within(ctx context.Context, run func(context.Context) error) error {
	return run(context.WithValue(ctx, interactionTransactionKey{}, true))
}

type interactionOutbox struct {
	events         []eventing.Event
	transactionKey interactionTransactionKey
	inTransaction  bool
}

func (outbox *interactionOutbox) Append(ctx context.Context, events ...eventing.Event) error {
	outbox.inTransaction = ctx.Value(outbox.transactionKey) == true
	outbox.events = append(outbox.events, events...)
	return nil
}

type interactionCampaignRepository struct {
	ports.CampaignRepository
	changed bool
}

func (repository *interactionCampaignRepository) RecordInteraction(
	_ context.Context,
	_ domain.CampaignInteraction,
) (bool, error) {
	return repository.changed, nil
}

var _ platformtx.UnitOfWork = interactionUnitOfWork{}
var _ eventing.OutboxAppender = (*interactionOutbox)(nil)
