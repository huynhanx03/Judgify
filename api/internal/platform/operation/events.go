package operation

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/platform/correlation"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
)

const (
	EventChangedV1 = "operation.changed.v1"
	AggregateType  = "operation"
)

type ChangedV1 struct {
	EventID     uuid.UUID `json:"event_id"`
	OperationID uuid.UUID `json:"operation_id"`
	Version     int64     `json:"version"`
}

func appendChanged(
	ctx context.Context,
	outbox eventing.OutboxAppender,
	operationID uuid.UUID,
	tenantID *uuid.UUID,
	version int64,
) error {
	eventID, err := uuid.NewV7()
	if err != nil {
		return ErrInvalidOperation
	}
	payload, err := json.Marshal(ChangedV1{
		EventID: eventID, OperationID: operationID, Version: version,
	})
	if err != nil {
		return ErrInvalidOperation
	}
	outboxTenantID := uuid.Nil
	if tenantID != nil {
		outboxTenantID = *tenantID
	}
	return outbox.Append(ctx, eventing.Event{
		ID: eventID, TenantID: outboxTenantID, Type: EventChangedV1,
		AggregateType: AggregateType, AggregateID: operationID,
		AggregateVersion: version, CorrelationID: correlation.FromContext(ctx),
		Payload: payload, OccurredAt: time.Now().UTC(),
	})
}
