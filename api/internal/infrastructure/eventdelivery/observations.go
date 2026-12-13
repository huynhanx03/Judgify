package eventdelivery

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"go.uber.org/zap"

	commonoutbox "github.com/huynhanx03/go-common/pkg/mq/outbox"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	notificationcontract "github.com/huynhanx03/judgify/internal/notification/contract"
	notificationdto "github.com/huynhanx03/judgify/internal/notification/contract"
)

const (
	notificationObservationHandler = "observation.notification-inbox"
)

// eventObservationRoutes terminates integration facts that already completed
// their only in-process side effect in the committing transaction. The route
// still strictly validates the durable envelope and records a CID-linked
// trace; it deliberately does not duplicate best-effort WebSocket delivery.
func eventObservationRoutes() []commonoutbox.Route {
	routes := make([]commonoutbox.Route, 0, 20)
	for _, eventType := range []string{
		notificationcontract.EventCreated,
		notificationcontract.EventRead,
	} {
		eventType := eventType
		routes = append(routes, strictJSONRoute(
			eventType,
			notificationObservationHandler,
			32<<10,
			func(
				message commonoutbox.Message,
				event notificationdto.InboxEventPayload,
			) error {
				return validateNotificationObservation(
					message,
					eventType,
					event,
				)
			},
			func(
				ctx context.Context,
				event notificationdto.InboxEventPayload,
			) error {
				logger.FromContext(ctx).Debug(
					"notification integration fact observed",
					zap.String("event_type", eventType),
					zap.Int64("inbox_version", event.InboxVersion),
				)
				return nil
			},
			nil,
		))
	}
	routes = append(routes, submissionWorkObservationRoutes()...)
	routes = append(routes, contestAdministrationObservationRoutes()...)
	routes = append(routes, problemAuthoringObservationRoutes()...)
	routes = append(routes, materialAuthoringObservationRoutes()...)
	routes = append(routes, identityObservationRoutes()...)
	return routes
}

func validateNotificationObservation(
	message commonoutbox.Message,
	eventType string,
	event notificationdto.InboxEventPayload,
) error {
	if event.UnreadCount < 0 || event.InboxVersion < 1 {
		return ErrInvalidEventDelivery
	}
	messageID, err := canonicalMessageUUID(message.ID)
	if err != nil {
		return ErrInvalidEventDelivery
	}
	expectation := eventEnvelopeExpectation{
		EventID:     messageID,
		Destination: eventType,
	}
	if event.Notification == nil {
		if eventType != notificationcontract.EventRead {
			return ErrInvalidEventDelivery
		}
		aggregateID, err := canonicalMessageUUID(string(message.Key))
		if err != nil {
			return ErrInvalidEventDelivery
		}
		expectation.AggregateType =
			notificationcontract.NotificationInboxAggregateType
		expectation.AggregateID = aggregateID
		expectation.AggregateVersion = event.InboxVersion
	} else {
		if err := validateNotificationProjection(*event.Notification); err != nil {
			return err
		}
		expectation.AggregateType =
			notificationcontract.NotificationAggregateType
		expectation.AggregateID = event.Notification.ID
		expectation.AggregateVersion = event.Notification.Version
		if eventType == notificationcontract.EventCreated &&
			event.Notification.ReadAt != nil {
			return ErrInvalidEventDelivery
		}
		if eventType == notificationcontract.EventRead &&
			event.Notification.ReadAt == nil {
			return ErrInvalidEventDelivery
		}
	}
	return validateEventEnvelope(message, expectation)
}

func validateNotificationProjection(
	event notificationdto.InboxNotificationPayload,
) error {
	if event.ID == uuid.Nil || event.Version < 1 ||
		event.CreatedAt.IsZero() ||
		event.Kind != notificationcontract.InboxItemNotification ||
		!notificationcontract.ValidType(event.Type) ||
		!notificationcontract.ValidCategory(event.Category) ||
		event.ReadAt != nil && event.ReadAt.IsZero() {
		return ErrInvalidEventDelivery
	}
	if event.TitleKey == nil || event.BodyKey == nil ||
		!notificationcontract.ValidMessageKey(*event.TitleKey) ||
		!notificationcontract.ValidMessageKey(*event.BodyKey) ||
		len(event.Params) > notificationcontract.MaximumParamsBytes ||
		(len(event.Params) > 0 && !json.Valid(event.Params)) {
		return ErrInvalidEventDelivery
	}
	if event.ActionPath != nil &&
		notificationcontract.ValidateActionPath(*event.ActionPath) != nil {
		return ErrInvalidEventDelivery
	}
	return nil
}
