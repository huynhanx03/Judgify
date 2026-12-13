package eventdelivery

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	commonlogger "github.com/huynhanx03/judgify/internal/platform/logging"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	commonoutbox "github.com/huynhanx03/go-common/pkg/mq/outbox"
	notificationcampaign "github.com/huynhanx03/judgify/internal/application/workflow/notificationcampaign"
	"github.com/huynhanx03/judgify/internal/notification/contract"
	"github.com/huynhanx03/judgify/internal/tenantctx"

	temporalclient "go.temporal.io/sdk/client"
)

func TestCampaignOutboxChangeSignalsOneStableTemporalWorkflow(t *testing.T) {
	t.Parallel()

	client := &recordingCampaignTemporalClient{}
	route := campaignScheduleRoute(client)
	campaignID := uuid.MustParse("00000000-0000-7000-8000-000000000021")
	tenantID := uuid.MustParse("00000000-0000-7000-8000-000000000022")
	event := contract.CampaignChanged{TenantID: tenantID, CampaignID: campaignID, Version: 4}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("Marshal campaign change: %v", err)
	}
	message := campaignChangedMessage(t, event, payload)

	if err := route.Handle(context.Background(), message); err != nil {
		t.Fatalf("deliver campaign change: %v", err)
	}
	workflowID := "notification-campaign/" + campaignID.String()
	if client.workflowID != workflowID || client.options.ID != workflowID ||
		client.options.TaskQueue != notificationcampaign.TaskQueue ||
		client.signalName != notificationcampaign.ScheduleChangedSignal ||
		client.workflowName != notificationcampaign.WorkflowName {
		t.Fatalf("workflow start identity = %+v", client)
	}
	if signal, ok := client.signalArg.(contract.CampaignChanged); !ok || signal != event {
		t.Fatalf("signal = %#v", client.signalArg)
	}
	if len(client.workflowArgs) != 1 {
		t.Fatalf("workflow arguments = %#v", client.workflowArgs)
	}
	schedule, ok := client.workflowArgs[0].(notificationcampaign.Schedule)
	if !ok || schedule.TenantID != tenantID || schedule.CampaignID != campaignID || schedule.Version != event.Version {
		t.Fatalf("workflow schedule = %#v", client.workflowArgs[0])
	}
}

func TestCampaignInteractionOutboxSignalsStableStatsWorkflow(t *testing.T) {
	t.Parallel()

	client := &recordingCampaignTemporalClient{}
	event := contract.CampaignInteractionRecorded{
		TenantID:   uuid.MustParse("00000000-0000-7000-8000-000000000052"),
		CampaignID: uuid.MustParse("00000000-0000-7000-8000-000000000053"),
	}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("Marshal campaign interaction: %v", err)
	}
	scope, err := tenantctx.Tenant(event.TenantID)
	if err != nil {
		t.Fatalf("Create tenant scope: %v", err)
	}
	if err := campaignInteractionStatsRoute(client).Handle(
		tenantctx.WithContext(context.Background(), scope),
		campaignInteractionMessage(t, event, payload),
	); err != nil {
		t.Fatalf("deliver interaction event: %v", err)
	}
	workflowID := "notification-campaign-stats/" + event.CampaignID.String()
	if client.workflowID != workflowID || client.options.ID != workflowID ||
		client.options.TaskQueue != notificationcampaign.TaskQueue ||
		client.signalName != notificationcampaign.CampaignStatsSignal ||
		client.workflowName != notificationcampaign.CampaignStatsWorkflowName {
		t.Fatalf("stats workflow start identity = %+v", client)
	}
	expected := notificationcampaign.StatsRefresh{TenantID: event.TenantID, CampaignID: event.CampaignID}
	if signal, ok := client.signalArg.(notificationcampaign.StatsRefresh); !ok || signal != expected {
		t.Fatalf("stats signal = %#v", client.signalArg)
	}
	if len(client.workflowArgs) != 1 || client.workflowArgs[0] != expected {
		t.Fatalf("workflow input = %#v", client.workflowArgs)
	}
}

func TestCampaignInteractionOutboxRejectsWrongTenantScope(t *testing.T) {
	t.Parallel()

	client := &recordingCampaignTemporalClient{}
	event := contract.CampaignInteractionRecorded{
		TenantID:   uuid.MustParse("00000000-0000-7000-8000-000000000062"),
		CampaignID: uuid.MustParse("00000000-0000-7000-8000-000000000063"),
	}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("Marshal campaign interaction: %v", err)
	}
	otherScope, err := tenantctx.Tenant(uuid.MustParse("00000000-0000-7000-8000-000000000064"))
	if err != nil {
		t.Fatalf("Create tenant scope: %v", err)
	}
	err = campaignInteractionStatsRoute(client).Handle(
		tenantctx.WithContext(context.Background(), otherScope),
		campaignInteractionMessage(t, event, payload),
	)
	if !errors.Is(err, ErrInvalidEventDelivery) || client.workflowID != "" {
		t.Fatalf("wrong-scope delivery = %v; Temporal client = %+v", err, client)
	}
}

func TestCampaignOutboxRejectsMismatchedAggregateBeforeTemporalCall(t *testing.T) {
	t.Parallel()

	client := &recordingCampaignTemporalClient{}
	wrongCampaignID := uuid.MustParse("00000000-0000-7000-8000-000000000031")
	event := contract.CampaignChanged{
		TenantID:   uuid.MustParse("00000000-0000-7000-8000-000000000032"),
		CampaignID: uuid.MustParse("00000000-0000-7000-8000-000000000033"),
		Version:    1,
	}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("Marshal campaign change: %v", err)
	}
	message := campaignChangedMessage(t, event, payload)
	message.Key = []byte(wrongCampaignID.String())

	if err := campaignScheduleRoute(client).Handle(context.Background(), message); err == nil {
		t.Fatal("mismatched outbox aggregate was accepted")
	}
	if client.workflowID != "" {
		t.Fatalf("Temporal was called for an invalid event: %+v", client)
	}
}

func campaignChangedMessage(
	t *testing.T,
	event contract.CampaignChanged,
	payload []byte,
) commonoutbox.Message {
	t.Helper()
	eventID := uuid.MustParse("00000000-0000-7000-8000-000000000041")
	return commonoutbox.Message{
		ID: eventID.String(), Destination: contract.EventCampaignChanged,
		Key: []byte(event.CampaignID.String()), Payload: payload,
		Metadata: commonoutbox.Metadata{
			CorrelationID: "018f5fbe-3d77-7e10-8fd1-8b6f1ca32e17",
			Attributes: []commonoutbox.Attribute{
				{Key: "aggregate_type", Value: contract.CampaignAggregateType},
				{Key: "aggregate_version", Value: strconv.FormatInt(event.Version, 10)},
				{Key: "occurred_at", Value: "2026-12-06T00:00:00Z"},
			},
		},
	}
}

func campaignInteractionMessage(
	t *testing.T,
	event contract.CampaignInteractionRecorded,
	payload []byte,
) commonoutbox.Message {
	t.Helper()
	eventID := uuid.MustParse("00000000-0000-7000-8000-000000000051")
	return commonoutbox.Message{
		ID: eventID.String(), Destination: contract.EventCampaignInteractionRecorded,
		Key: []byte(eventID.String()), Payload: payload,
		Metadata: commonoutbox.Metadata{
			CorrelationID: "018f5fbe-3d77-7e10-8fd1-8b6f1ca32e17",
			Attributes: []commonoutbox.Attribute{
				{Key: "aggregate_type", Value: contract.CampaignInteractionAggregateType},
				{Key: "aggregate_version", Value: "1"},
				{Key: "occurred_at", Value: "2026-12-06T00:00:00Z"},
			},
		},
	}
}

type recordingCampaignTemporalClient struct {
	temporalclient.Client
	workflowID   string
	signalName   string
	signalArg    any
	options      temporalclient.StartWorkflowOptions
	workflowName any
	workflowArgs []any
}

func (client *recordingCampaignTemporalClient) SignalWithStartWorkflow(
	_ context.Context,
	workflowID string,
	signalName string,
	signalArg any,
	options temporalclient.StartWorkflowOptions,
	workflow any,
	workflowArgs ...any,
) (temporalclient.WorkflowRun, error) {
	client.workflowID = workflowID
	client.signalName = signalName
	client.signalArg = signalArg
	client.options = options
	client.workflowName = workflow
	client.workflowArgs = workflowArgs
	return nil, nil
}

func TestStrictJSONRouteEnrichesConsumerLogsWithEventIdentity(t *testing.T) {
	t.Parallel()

	type payload struct {
		Value string `json:"value"`
	}
	eventID := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	core, logs := observer.New(zap.DebugLevel)
	ctx := commonlogger.WithContext(context.Background(), zap.New(core))
	route := strictJSONRoute(
		"account.changed.v1",
		"projection",
		1024,
		func(message commonoutbox.Message, _ payload) error {
			if message.ID != eventID.String() {
				return ErrInvalidEventDelivery
			}
			return nil
		},
		func(ctx context.Context, _ payload) error {
			commonlogger.FromContext(ctx).Info("event consumed")
			return nil
		},
		nil,
	)
	encoded, err := json.Marshal(payload{Value: "safe"})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if err := route.Handle(ctx, commonoutbox.Message{
		ID: eventID.String(), Payload: encoded,
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	entries := logs.FilterMessage("event consumed").All()
	if len(entries) != 1 || entries[0].ContextMap()["event_id"] != eventID.String() {
		t.Fatalf("event log entries = %+v", entries)
	}
}

func TestValidateEventEnvelopeBindsIdentityAggregateVersionCIDAndTime(t *testing.T) {
	t.Parallel()

	eventID := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	aggregateID := uuid.MustParse("00000000-0000-7000-8000-000000000002")
	occurredAt := time.Date(2026, time.July, 30, 12, 0, 0, 123456789, time.UTC)
	cid := "018f5fbe-3d77-7e10-8fd1-8b6f1ca32e17"
	message := commonoutbox.Message{
		ID:          eventID.String(),
		Destination: "account.changed.v1",
		Key:         []byte(aggregateID.String()),
		Metadata: commonoutbox.Metadata{
			CorrelationID: cid,
			Attributes: []commonoutbox.Attribute{
				{Key: "aggregate_type", Value: "account"},
				{Key: "aggregate_version", Value: "7"},
				{
					Key:   "occurred_at",
					Value: occurredAt.Truncate(time.Microsecond).Format(time.RFC3339Nano),
				},
			},
		},
	}
	expected := eventEnvelopeExpectation{
		EventID:          eventID,
		Destination:      "account.changed.v1",
		AggregateType:    "account",
		AggregateID:      aggregateID,
		AggregateVersion: 7,
		CorrelationID:    cid,
		OccurredAt:       occurredAt,
	}
	if err := validateEventEnvelope(message, expected); err != nil {
		t.Fatalf("validateEventEnvelope: %v", err)
	}

	message.Metadata.Attributes = append(
		message.Metadata.Attributes,
		commonoutbox.Attribute{Key: "aggregate_version", Value: "7"},
	)
	if !errors.Is(validateEventEnvelope(message, expected), ErrInvalidEventDelivery) {
		t.Fatal("duplicate aggregate version was accepted")
	}
}

func TestStrictJSONRouteRejectsUnknownFieldsBeforeConsumer(t *testing.T) {
	t.Parallel()

	type payload struct {
		ID uuid.UUID `json:"id"`
	}
	consumed := false
	route := strictJSONRoute(
		"account.changed.v1",
		"projection",
		1024,
		func(commonoutbox.Message, payload) error { return nil },
		func(context.Context, payload) error {
			consumed = true
			return nil
		},
		nil,
	)
	encoded, err := json.Marshal(map[string]any{
		"id":         uuid.New(),
		"unexpected": true,
	})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	err = route.Handle(context.Background(), commonoutbox.Message{Payload: encoded})
	var failure *commonoutbox.PublishError
	if !errors.As(err, &failure) || failure.Code != "invalid_event_payload" ||
		failure.Retryable || consumed {
		t.Fatalf("route failure = %#v, consumed=%t", err, consumed)
	}
}

func TestIdentitySecurityRevocationTargetsExactSessionOrSubject(t *testing.T) {
	t.Parallel()

	userID := uuid.MustParse("00000000-0000-7000-8000-000000000021")
	sessionID := uuid.MustParse("00000000-0000-7000-8000-000000000022")
	revoker := &recordingConnectionRevoker{}
	if err := revokeIdentitySecurityConnections(
		context.Background(),
		revoker,
		securityNotificationDefinition{
			EventType:  "identity.session.revoked.v1",
			Revocation: securityConnectionRevocationSession,
		},
		identitySecurityEvent{TargetSessionID: sessionID.String()},
	); err != nil {
		t.Fatalf("revoke session: %v", err)
	}
	if len(revoker.sessions) != 1 || revoker.sessions[0] != sessionID ||
		len(revoker.subjects) != 0 {
		t.Fatalf("session revocations = %v, subjects = %v", revoker.sessions, revoker.subjects)
	}

	if err := revokeIdentitySecurityConnections(
		context.Background(),
		revoker,
		securityNotificationDefinition{
			EventType:  "identity.sessions.revoked_all.v1",
			Revocation: securityConnectionRevocationSubject,
		},
		identitySecurityEvent{UserID: userID.String()},
	); err != nil {
		t.Fatalf("revoke subject: %v", err)
	}
	if len(revoker.subjects) != 1 || revoker.subjects[0] != userID {
		t.Fatalf("subject revocations = %v", revoker.subjects)
	}
}

func TestIdentitySecurityRevocationFailureRemainsRetryable(t *testing.T) {
	t.Parallel()

	revoker := &recordingConnectionRevoker{err: errors.New("hub unavailable")}
	err := revokeIdentitySecurityConnections(
		context.Background(),
		revoker,
		securityNotificationDefinition{
			EventType:  "identity.password.changed.v1",
			Revocation: securityConnectionRevocationSubject,
		},
		identitySecurityEvent{UserID: uuid.NewString()},
	)
	var failure *commonoutbox.PublishError
	if !errors.As(err, &failure) || !failure.Retryable ||
		failure.Code != "realtime_revocation_failed" {
		t.Fatalf("revocation failure = %#v", err)
	}
}

type recordingConnectionRevoker struct {
	subjects []uuid.UUID
	sessions []uuid.UUID
	err      error
}

func (revoker *recordingConnectionRevoker) RevokeAllAuthenticated(context.Context) (int, error) {
	return 0, revoker.err
}

func (revoker *recordingConnectionRevoker) RevokeSubject(
	_ context.Context,
	userID uuid.UUID,
) (int, error) {
	revoker.subjects = append(revoker.subjects, userID)
	return 1, revoker.err
}

func (revoker *recordingConnectionRevoker) RevokeSession(
	_ context.Context,
	sessionID uuid.UUID,
) (int, error) {
	revoker.sessions = append(revoker.sessions, sessionID)
	return 1, revoker.err
}
