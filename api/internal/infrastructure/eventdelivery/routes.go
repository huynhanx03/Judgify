package eventdelivery

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	temporalclient "go.temporal.io/sdk/client"

	commonjson "github.com/huynhanx03/go-common/pkg/encoding/json"
	commonoutbox "github.com/huynhanx03/go-common/pkg/mq/outbox"
	notificationcampaign "github.com/huynhanx03/judgify/internal/application/workflow/notificationcampaign"
	contract "github.com/huynhanx03/judgify/internal/notification/contract"
	"github.com/huynhanx03/judgify/internal/platform/correlation"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/infrastructure/composition"
	operationworkflow "github.com/huynhanx03/judgify/internal/application/workflow/operation"
	platformoperation "github.com/huynhanx03/judgify/internal/platform/operation"
	platformdelivery "github.com/huynhanx03/judgify/internal/platform/eventdelivery"
	"github.com/huynhanx03/judgify/internal/platform/tracing"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

type eventEnvelopeExpectation struct {
	EventID          uuid.UUID
	Destination      string
	AggregateType    string
	AggregateID      uuid.UUID
	AggregateVersion int64
	CorrelationID    string
	OccurredAt       time.Time
}

type eventPayloadValidator[Event any] func(
	commonoutbox.Message,
	Event,
) error

type eventPayloadConsumer[Event any] func(
	context.Context,
	Event,
) error

type eventErrorClassifier func(error) error

func eventDeliveryRoutes(
	container *composition.Container,
	database *internalent.EntClient,
	temporal temporalclient.Client,
) ([]commonoutbox.Route, []platformdelivery.Reconciler, error) {
	if container == nil || container.Notification == nil ||
		container.Notification.Consumer == nil || container.Realtime == nil ||
		container.Realtime.Publisher == nil || container.Identity == nil || container.Contest == nil ||
		container.Contest.RatingService == nil || database == nil {
		return nil, nil, ErrInvalidEventDelivery
	}
	routes := make([]commonoutbox.Route, 0, 12)
	if temporal != nil {
		routes = append(routes,
			campaignScheduleRoute(temporal),
			campaignInteractionStatsRoute(temporal),
			operationWorkflowRoute(temporal),
			contestLifecycleWorkflowRoute(temporal),
		)
	}
	var authorizationReconciler authorizationRuntimeReconciler
	if candidate, ok := container.Identity.AuthorizationRuntime.(authorizationRuntimeReconciler); ok {
		authorizationReconciler = candidate
	}
	notificationRoutes, err := eventNotificationRoutes(
		container.Notification.Consumer,
		container.Realtime.Publisher,
		container.Realtime.Publisher,
		container.Realtime.AuthorizationSource,
		authorizationReconciler,
	)
	if err != nil {
		return nil, nil, err
	}
	routes = append(routes, notificationRoutes...)
	contestRoutes, err := eventContestRealtimeRoutes(
		container.Realtime.Publisher,
	)
	if err != nil {
		return nil, nil, err
	}
	routes = append(routes, contestRoutes...)
	ratingRoute, err := eventRatingRoute(
		container.Contest.RatingService,
		container.Notification.Consumer,
		container.Realtime.Publisher,
	)
	if err != nil {
		return nil, nil, err
	}
	routes = append(routes, ratingRoute)
	ratingActivationRoute, err :=
		eventRatingProjectionActivatedRoute(
			database,
			container.Realtime.Publisher,
		)
	if err != nil {
		return nil, nil, err
	}
	routes = append(routes, ratingActivationRoute)
	routes = append(routes, eventObservationRoutes()...)
	for index := range routes {
		handle := routes[index].Handle
		routes[index].Handle = func(ctx context.Context, message commonoutbox.Message) error {
			origin := ""
			for _, attribute := range message.Metadata.Attributes {
				if attribute.Key == "traceparent" {
					origin = attribute.Value
					break
				}
			}
			ctx, span := tracing.StartDurableWork(ctx, "outbox.deliver", origin)
			defer span.End()
			tenantIDText := ""
			for _, attribute := range message.Metadata.Attributes {
				if attribute.Key == "tenant_id" {
					if tenantIDText != "" {
						return ErrInvalidEventDelivery
					}
					tenantIDText = attribute.Value
				}
			}
			if tenantIDText != "" {
				tenantID, parseErr := canonicalMessageUUID(tenantIDText)
				if parseErr != nil {
					return ErrInvalidEventDelivery
				}
				scope, scopeErr := tenantctx.Tenant(tenantID)
				if scopeErr != nil {
					return ErrInvalidEventDelivery
				}
				ctx = tenantctx.WithContext(ctx, scope)
			} else {
				ctx = tenantctx.WithoutScope(ctx)
			}
			return handle(ctx, message)
		}
	}
	return routes, nil, nil
}

func operationWorkflowRoute(temporal temporalclient.Client) commonoutbox.Route {
	return strictJSONRoute(
		platformoperation.EventChangedV1,
		"temporal.operation",
		4<<10,
		func(message commonoutbox.Message, event platformoperation.ChangedV1) error {
			if event.EventID == uuid.Nil || event.OperationID == uuid.Nil || event.Version < 1 {
				return ErrInvalidEventDelivery
			}
			messageID, err := canonicalMessageUUID(message.ID)
			if err != nil {
				return ErrInvalidEventDelivery
			}
			return validateEventEnvelope(message, eventEnvelopeExpectation{
				EventID: messageID, Destination: platformoperation.EventChangedV1,
				AggregateType: platformoperation.AggregateType,
				AggregateID: event.OperationID, AggregateVersion: event.Version,
			})
		},
		func(ctx context.Context, event platformoperation.ChangedV1) error {
			input := operationworkflow.Input{OperationID: event.OperationID}
			if tenantID, err := tenantctx.RequireTenant(ctx); err == nil {
				input.TenantID = &tenantID
			} else if _, scoped := tenantctx.FromContext(ctx); scoped {
				return ErrInvalidEventDelivery
			}
			workflowID := "operation/" + event.OperationID.String()
			_, err := temporal.SignalWithStartWorkflow(
				ctx, workflowID, operationworkflow.ChangedSignal, event,
				temporalclient.StartWorkflowOptions{ID: workflowID, TaskQueue: operationworkflow.TaskQueue},
				operationworkflow.WorkflowName, input,
			)
			return err
		},
		func(err error) error {
			return retryableEventFailure("operation_workflow_signal_failed", err)
		},
	)
}

func campaignScheduleRoute(temporal temporalclient.Client) commonoutbox.Route {
	return strictJSONRoute(
		contract.EventCampaignChanged,
		"temporal.notification-campaign-schedule",
		4<<10,
		func(message commonoutbox.Message, event contract.CampaignChanged) error {
			if event.Validate() != nil {
				return ErrInvalidEventDelivery
			}
			messageID, err := canonicalMessageUUID(message.ID)
			if err != nil {
				return ErrInvalidEventDelivery
			}
			return validateEventEnvelope(message, eventEnvelopeExpectation{
				EventID:          messageID,
				Destination:      contract.EventCampaignChanged,
				AggregateType:    contract.CampaignAggregateType,
				AggregateID:      event.CampaignID,
				AggregateVersion: event.Version,
			})
		},
		func(ctx context.Context, event contract.CampaignChanged) error {
			workflowID := "notification-campaign/" + event.CampaignID.String()
			_, err := temporal.SignalWithStartWorkflow(
				ctx,
				workflowID,
				notificationcampaign.ScheduleChangedSignal,
				event,
				temporalclient.StartWorkflowOptions{
					ID:        workflowID,
					TaskQueue: notificationcampaign.TaskQueue,
				},
				notificationcampaign.WorkflowName,
				notificationcampaign.Schedule{
					TenantID:   event.TenantID,
					CampaignID: event.CampaignID,
					Version:    event.Version,
				},
			)
			return err
		},
		func(err error) error {
			return retryableEventFailure("campaign_schedule_signal_failed", err)
		},
	)
}

func campaignInteractionStatsRoute(temporal temporalclient.Client) commonoutbox.Route {
	return strictJSONRoute(
		contract.EventCampaignInteractionRecorded,
		"temporal.notification-campaign-stats",
		4<<10,
		func(message commonoutbox.Message, event contract.CampaignInteractionRecorded) error {
			if event.Validate() != nil {
				return ErrInvalidEventDelivery
			}
			eventID, err := canonicalMessageUUID(message.ID)
			if err != nil {
				return ErrInvalidEventDelivery
			}
			return validateEventEnvelope(message, eventEnvelopeExpectation{
				EventID:          eventID,
				Destination:      contract.EventCampaignInteractionRecorded,
				AggregateType:    contract.CampaignInteractionAggregateType,
				AggregateID:      eventID,
				AggregateVersion: 1,
			})
		},
		func(ctx context.Context, event contract.CampaignInteractionRecorded) error {
			tenantID, err := tenantctx.RequireTenant(ctx)
			if err != nil || tenantID != event.TenantID {
				return ErrInvalidEventDelivery
			}
			request := notificationcampaign.StatsRefresh{TenantID: tenantID, CampaignID: event.CampaignID}
			workflowID := "notification-campaign-stats/" + event.CampaignID.String()
			_, err = temporal.SignalWithStartWorkflow(
				ctx,
				workflowID,
				notificationcampaign.CampaignStatsSignal,
				request,
				temporalclient.StartWorkflowOptions{
					ID: workflowID, TaskQueue: notificationcampaign.TaskQueue,
				},
				notificationcampaign.CampaignStatsWorkflowName,
				request,
			)
			return err
		},
		func(err error) error {
			return retryableEventFailure("campaign_stats_signal_failed", err)
		},
	)
}

func strictJSONRoute[Event any](
	destination string,
	handlerName string,
	maximumPayloadBytes int,
	validate eventPayloadValidator[Event],
	consume eventPayloadConsumer[Event],
	classify eventErrorClassifier,
) commonoutbox.Route {
	return commonoutbox.Route{
		Destination: destination,
		HandlerName: handlerName,
		Handle: func(ctx context.Context, message commonoutbox.Message) error {
			if maximumPayloadBytes <= 0 || validate == nil || consume == nil {
				return permanentEventFailure(
					"invalid_event_handler",
					ErrInvalidEventDelivery,
				)
			}
			var event Event
			if err := commonjson.UnmarshalStrictLimit(
				message.Payload,
				&event,
				maximumPayloadBytes,
			); err != nil {
				return permanentEventFailure("invalid_event_payload", err)
			}
			if err := validate(message, event); err != nil {
				return permanentEventFailure("invalid_event_envelope", err)
			}
			eventContext := logger.WithFields(
				ctx,
				logger.String("event_id", message.ID),
			)
			if err := consume(eventContext, event); err != nil {
				if classify != nil {
					return classify(err)
				}
				return err
			}
			return nil
		},
	}
}

func validateEventEnvelope(
	message commonoutbox.Message,
	expected eventEnvelopeExpectation,
) error {
	messageID, err := canonicalMessageUUID(message.ID)
	if err != nil || messageID != expected.EventID ||
		message.Destination != expected.Destination {
		return ErrInvalidEventDelivery
	}
	aggregateID, err := canonicalMessageUUID(string(message.Key))
	if err != nil || aggregateID != expected.AggregateID {
		return ErrInvalidEventDelivery
	}
	aggregateType, err := uniqueMessageAttribute(message, "aggregate_type")
	if err != nil || aggregateType != expected.AggregateType {
		return ErrInvalidEventDelivery
	}
	versionText, err := uniqueMessageAttribute(message, "aggregate_version")
	if err != nil {
		return ErrInvalidEventDelivery
	}
	version, err := strconv.ParseInt(versionText, 10, 64)
	if err != nil || version != expected.AggregateVersion {
		return ErrInvalidEventDelivery
	}
	if correlation.Validate(message.Metadata.CorrelationID) != nil ||
		expected.CorrelationID != "" &&
			message.Metadata.CorrelationID != expected.CorrelationID {
		return ErrInvalidEventDelivery
	}
	occurredText, err := uniqueMessageAttribute(message, "occurred_at")
	if err != nil {
		return ErrInvalidEventDelivery
	}
	occurredAt, err := time.Parse(time.RFC3339Nano, occurredText)
	if err != nil || occurredAt.IsZero() {
		return ErrInvalidEventDelivery
	}
	if !expected.OccurredAt.IsZero() &&
		absoluteDuration(occurredAt.Sub(expected.OccurredAt.UTC())) > time.Microsecond {
		return ErrInvalidEventDelivery
	}
	return nil
}

func uniqueMessageAttribute(
	message commonoutbox.Message,
	key string,
) (string, error) {
	value := ""
	found := false
	for _, attribute := range message.Metadata.Attributes {
		if attribute.Key != key {
			continue
		}
		if found {
			return "", ErrInvalidEventDelivery
		}
		value = attribute.Value
		found = true
	}
	if !found || value == "" {
		return "", ErrInvalidEventDelivery
	}
	return value, nil
}

func canonicalMessageUUID(value string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(value)
	if err != nil || parsed == uuid.Nil || parsed.String() != value {
		return uuid.Nil, ErrInvalidEventDelivery
	}
	return parsed, nil
}

func permanentEventFailure(code string, cause error) error {
	return &commonoutbox.PublishError{
		Code:      code,
		Retryable: false,
		Ambiguous: false,
		Cause:     cause,
	}
}

func retryableEventFailure(code string, cause error) error {
	if cause == nil {
		cause = ErrInvalidEventDelivery
	}
	var classified *commonoutbox.PublishError
	if errors.As(cause, &classified) {
		return cause
	}
	return &commonoutbox.PublishError{
		Code:      code,
		Retryable: true,
		Ambiguous: true,
		Cause:     cause,
	}
}

func absoluteDuration(value time.Duration) time.Duration {
	if value < 0 {
		return -value
	}
	return value
}
