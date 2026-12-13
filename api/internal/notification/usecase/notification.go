package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/huynhanx03/go-common/pkg/common/apperr"
	commontx "github.com/huynhanx03/go-common/pkg/common/tx"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	contract "github.com/huynhanx03/judgify/internal/notification/contract"
	entity "github.com/huynhanx03/judgify/internal/notification/domain"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	"github.com/huynhanx03/judgify/internal/ports"
)

type notificationService struct {
	repository   ports.Repository
	transactions commontx.Manager
	snapshots    commontx.Manager
	outbox       eventing.OutboxAppender
	now          func() time.Time
	newID        func() (uuid.UUID, error)
}

func NewNotificationService(
	repository ports.Repository,
	transactions commontx.Manager,
	snapshots commontx.Manager,
	outbox eventing.OutboxAppender,
) (ports.Service, error) {
	if repository == nil || transactions == nil || snapshots == nil || outbox == nil {
		return nil, ports.ErrInvalidRequest
	}
	return &notificationService{
		repository:   repository,
		transactions: transactions,
		snapshots:    snapshots,
		outbox:       outbox,
		now:          func() time.Time { return time.Now().UTC() },
		newID:        uuid.NewV7,
	}, nil
}

var _ ports.Service = (*notificationService)(nil)

func (service *notificationService) CreateFromEvent(
	ctx context.Context,
	command ports.CreateCommand,
) (*contract.NotificationResponse, bool, error) {
	if ctx == nil || validateCreateCommand(command) != nil {
		return nil, false, notificationError(ports.ErrInvalidRequest)
	}
	command.OccurredAt = command.OccurredAt.UTC()
	var (
		created *entity.Notification
		inbox   entity.InboxState
		changed bool
	)
	err := service.transactions.DoInTx(ctx, func(txCtx context.Context) error {
		var err error
		created, inbox, changed, err = service.repository.Create(txCtx, command)
		if err != nil || !changed {
			return err
		}
		return service.appendMutationEvent(
			txCtx, contract.EventCreated, contract.NotificationAggregateType,
			created.ID, created.Version, created, inbox, command.SourceEventID,
			service.now().UTC(),
		)
	})
	if err != nil {
		return nil, false, notificationError(err)
	}
	if !changed {
		return toNotificationResponse(created), false, nil
	}
	logger.FromContext(ctx).Info(
		"notification persisted",
		zap.String("notification_id", created.ID.String()),
		zap.String("user_id", created.UserID.String()),
		zap.Int64("inbox_version", inbox.Version),
	)
	return toNotificationResponse(created), true, nil
}

func (service *notificationService) Find(
	ctx context.Context,
	userID uuid.UUID,
	request *contract.ListRequest,
) (*contract.ListResponse, error) {
	if ctx == nil || userID == uuid.Nil {
		return nil, notificationError(ports.ErrInvalidRequest)
	}
	query := ports.ListQuery{UserID: userID, Limit: contract.DefaultPageSize, Now: service.now().UTC()}
	if request != nil {
		query.Cursor = request.Cursor
		if request.Limit > 0 {
			query.Limit = request.Limit
		}
	}
	if query.Limit < 1 || query.Limit > contract.MaximumPageSize {
		return nil, notificationError(ports.ErrInvalidRequest)
	}
	var (
		records []entity.Notification
		next    *string
		inbox   entity.InboxState
	)
	err := service.snapshots.DoInTx(ctx, func(txCtx context.Context) error {
		var err error
		records, next, inbox, err = service.repository.Find(txCtx, query)
		return err
	})
	if err != nil {
		return nil, notificationError(err)
	}
	items := make([]contract.NotificationResponse, len(records))
	for index := range records {
		items[index] = *toNotificationResponse(&records[index])
	}
	return &contract.ListResponse{
		Items: items, NextCursor: cloneString(next),
		UnreadCount: totalUnread(inbox), InboxVersion: inbox.Version,
	}, nil
}

func (service *notificationService) Unread(
	ctx context.Context,
	userID uuid.UUID,
) (*contract.UnreadCountResponse, error) {
	if ctx == nil || userID == uuid.Nil {
		return nil, notificationError(ports.ErrInvalidRequest)
	}
	var inbox entity.InboxState
	err := service.snapshots.DoInTx(ctx, func(txCtx context.Context) error {
		var err error
		inbox, err = service.repository.Unread(txCtx, userID, service.now().UTC())
		return err
	})
	if err != nil {
		return nil, notificationError(err)
	}
	return &contract.UnreadCountResponse{Count: totalUnread(inbox), Version: inbox.Version}, nil
}

func (service *notificationService) MarkRead(
	ctx context.Context,
	userID uuid.UUID,
	notificationID uuid.UUID,
) (*contract.MutationResponse, error) {
	return service.mutate(ctx, userID, notificationID, contract.EventRead, func(
		txCtx context.Context,
		now time.Time,
	) (ports.MutationResult, error) {
		return service.repository.MarkRead(txCtx, userID, notificationID, now)
	})
}

func (service *notificationService) MarkAllRead(
	ctx context.Context,
	userID uuid.UUID,
) (*contract.MutationResponse, error) {
	if ctx == nil || userID == uuid.Nil {
		return nil, notificationError(ports.ErrInvalidRequest)
	}
	now := service.now().UTC()
	var result ports.MutationResult
	err := service.transactions.DoInTx(ctx, func(txCtx context.Context) error {
		var err error
		result, err = service.repository.MarkAllRead(txCtx, userID, now)
		if err != nil || !result.Changed {
			return err
		}
		return service.appendMutationEvent(
			txCtx, contract.EventRead, contract.NotificationInboxAggregateType,
			userID, result.Inbox.Version, nil, result.Inbox, uuid.Nil, now,
		)
	})
	if err != nil {
		return nil, notificationError(err)
	}
	service.logMutation(ctx, contract.EventRead, userID, nil, result)
	return toMutationResponse(result), nil
}

func (service *notificationService) Preferences(
	ctx context.Context,
	userID uuid.UUID,
) ([]contract.PreferenceResponse, error) {
	if ctx == nil || userID == uuid.Nil {
		return nil, notificationError(ports.ErrInvalidRequest)
	}
	var values []entity.Preference
	err := service.snapshots.DoInTx(ctx, func(txCtx context.Context) error {
		var err error
		values, err = service.repository.Preferences(txCtx, userID)
		return err
	})
	if err != nil {
		return nil, notificationError(err)
	}
	result := make([]contract.PreferenceResponse, len(values))
	for index := range values {
		result[index] = toPreferenceResponse(values[index])
	}
	return result, nil
}

func (service *notificationService) UpdatePreference(
	ctx context.Context,
	userID uuid.UUID,
	request *contract.UpdatePreferenceRequest,
) (*contract.PreferenceResponse, error) {
	if ctx == nil || userID == uuid.Nil || request == nil {
		return nil, notificationError(ports.ErrInvalidRequest)
	}
	var value entity.Preference
	err := service.transactions.DoInTx(ctx, func(txCtx context.Context) error {
		var err error
		value, err = service.repository.UpdatePreference(
			txCtx, userID, request.Category, request.InApp,
			request.ExpectedVersion, service.now().UTC(),
		)
		return err
	})
	if err != nil {
		return nil, notificationError(err)
	}
	return preferenceResponsePointer(value), nil
}

type mutationFunc func(context.Context, time.Time) (ports.MutationResult, error)

func (service *notificationService) mutate(
	ctx context.Context,
	userID uuid.UUID,
	notificationID uuid.UUID,
	eventType string,
	mutation mutationFunc,
) (*contract.MutationResponse, error) {
	if ctx == nil || userID == uuid.Nil || notificationID == uuid.Nil {
		return nil, notificationError(ports.ErrInvalidRequest)
	}
	now := service.now().UTC()
	var result ports.MutationResult
	err := service.transactions.DoInTx(ctx, func(txCtx context.Context) error {
		var err error
		result, err = mutation(txCtx, now)
		if err != nil || !result.Changed {
			return err
		}
		return service.appendMutationEvent(
			txCtx, eventType, contract.NotificationAggregateType,
			notificationID, result.Notification.Version, result.Notification,
			result.Inbox, uuid.Nil, now,
		)
	})
	if err != nil {
		return nil, notificationError(err)
	}
	service.logMutation(ctx, eventType, userID, &notificationID, result)
	return toMutationResponse(result), nil
}

func (service *notificationService) appendMutationEvent(
	ctx context.Context,
	eventType string,
	aggregateType string,
	aggregateID uuid.UUID,
	aggregateVersion int64,
	notification *entity.Notification,
	inbox entity.InboxState,
	causationID uuid.UUID,
	occurredAt time.Time,
) error {
	eventID, err := service.newID()
	if err != nil || eventID == uuid.Nil {
		return fmt.Errorf("create notification event identity: %w", err)
	}
	payload, err := json.Marshal(contract.InboxEventPayload{
		UserID: inbox.UserID, Notification: toInboxNotificationPayload(notification),
		UnreadCount: totalUnread(inbox), InboxVersion: inbox.Version,
	})
	if err != nil {
		return fmt.Errorf("encode notification event payload: %w", err)
	}
	event := eventing.Event{
		ID: eventID, Type: eventType, AggregateType: aggregateType,
		AggregateID: aggregateID, AggregateVersion: aggregateVersion,
		Payload: payload, OccurredAt: occurredAt,
	}
	if causationID != uuid.Nil {
		event.CausationID = &causationID
	}
	if err := service.outbox.Append(ctx, event); err != nil {
		return fmt.Errorf("append notification event: %w", err)
	}
	return nil
}

func (service *notificationService) logMutation(
	ctx context.Context,
	eventType string,
	userID uuid.UUID,
	notificationID *uuid.UUID,
	result ports.MutationResult,
) {
	fields := []zap.Field{
		zap.String("user_id", userID.String()),
		zap.String("notification_event_type", eventType),
		zap.Bool("changed", result.Changed),
		zap.Int64("unread_count", totalUnread(result.Inbox)),
		zap.Int64("inbox_version", result.Inbox.Version),
	}
	if notificationID != nil {
		fields = append(fields, zap.String("notification_id", notificationID.String()))
	}
	logger.FromContext(ctx).Debug("notification inbox mutation completed", fields...)
}

func validateCreateCommand(command ports.CreateCommand) error {
	value := entity.Notification{
		ID:     uuid.MustParse("00000000-0000-7000-8000-000000000001"),
		UserID: command.UserID, Kind: contract.InboxItemNotification,
		Type: command.Type, Category: command.Category,
		TitleKey: cloneString(command.TitleKey), BodyKey: cloneString(command.BodyKey),
		Params:     append(json.RawMessage(nil), command.Params...),
		ActionPath: cloneString(command.ActionPath), SourceEventID: command.SourceEventID,
		Version: 1, CreatedAt: command.OccurredAt.UTC(),
	}
	return value.Validate()
}

func notificationError(err error) error {
	if err == nil {
		return nil
	}
	var applicationError *apperr.AppError
	if errors.As(err, &applicationError) {
		return err
	}
	switch {
	case errors.Is(err, ports.ErrInvalidRequest), errors.Is(err, ports.ErrInvalidCursor), errors.Is(err, contract.ErrInvalidNotification):
		return apperr.New(apperr.CodeBadRequest, "invalid notification request", err)
	case errors.Is(err, ports.ErrNotFound):
		return apperr.New(apperr.CodeNotFound, "notification not found", err)
	case errors.Is(err, ports.ErrPreferenceVersionConflict):
		return apperr.New(apperr.CodeConflict, "notification preference changed; reload and try again", err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return apperr.New(apperr.CodeDatabaseError, "notification service unavailable", err)
	}
}

func toNotificationResponse(value *entity.Notification) *contract.NotificationResponse {
	if value == nil {
		return nil
	}
	return &contract.NotificationResponse{
		ID: value.ID, Kind: value.Kind, Type: value.Type, Category: value.Category,
		TitleKey: cloneString(value.TitleKey), BodyKey: cloneString(value.BodyKey),
		Params: append(json.RawMessage(nil), value.Params...),
		Title:  cloneString(value.Title), SanitizedHTML: cloneString(value.SanitizedHTML),
		ActionPath: cloneString(value.ActionPath), Version: value.Version,
		CreatedAt: value.CreatedAt.UTC(), ReadAt: cloneTime(value.ReadAt),
	}
}

func toInboxNotificationPayload(value *entity.Notification) *contract.InboxNotificationPayload {
	response := toNotificationResponse(value)
	if response == nil {
		return nil
	}
	return &contract.InboxNotificationPayload{
		ID: response.ID, Kind: response.Kind, Type: response.Type,
		Category: response.Category, TitleKey: response.TitleKey,
		BodyKey: response.BodyKey, Params: response.Params,
		Title: response.Title, SanitizedHTML: response.SanitizedHTML,
		ActionPath: response.ActionPath, Version: response.Version,
		CreatedAt: response.CreatedAt, ReadAt: response.ReadAt,
	}
}

func toMutationResponse(result ports.MutationResult) *contract.MutationResponse {
	return &contract.MutationResponse{
		Notification: toNotificationResponse(result.Notification),
		UnreadCount:  totalUnread(result.Inbox), InboxVersion: result.Inbox.Version,
		Changed: result.Changed,
	}
}

func toPreferenceResponse(value entity.Preference) contract.PreferenceResponse {
	return contract.PreferenceResponse{
		Category: value.Category, InApp: value.InApp,
		Required: contract.RequiredCategory(value.Category), Version: value.Version,
	}
}

func preferenceResponsePointer(value entity.Preference) *contract.PreferenceResponse {
	response := toPreferenceResponse(value)
	return &response
}

func totalUnread(state entity.InboxState) int64 {
	return state.UnreadCount + state.CampaignUnreadCount
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := value.UTC()
	return &copy
}
