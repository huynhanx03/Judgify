package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/huynhanx03/judgify/internal/platform/correlation"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
)

const (
	problemAggregateType = problemcontract.AggregateProblem

	problemArchivedEventV1   = problemcontract.EventArchivedV1
	problemRestoredEventV1   = problemcontract.EventRestoredV1
	problemRolledBackEventV1 = problemcontract.EventRolledBackV1
)

type PublicationDependencies struct {
	Transactions platformtx.UnitOfWork
	Repository   ports.PublicationRepository
	Authorizer   ports.PublicationAuthorizer
	Audit        audit.Appender
	Outbox       eventing.OutboxAppender
}

type PublicationOption func(*publicationService) error

func WithPublicationClock(clock func() time.Time) PublicationOption {
	return func(service *publicationService) error {
		if clock == nil {
			return ports.ErrInvalidPublication
		}
		service.clock = clock
		return nil
	}
}

func WithPublicationIDGenerator(generator func() uuid.UUID) PublicationOption {
	return func(service *publicationService) error {
		if generator == nil {
			return ports.ErrInvalidPublication
		}
		service.newID = generator
		return nil
	}
}

type publicationService struct {
	dependencies PublicationDependencies
	clock        func() time.Time
	newID        func() uuid.UUID
}

func NewPublicationService(
	dependencies PublicationDependencies,
	options ...PublicationOption,
) (ports.PublicationService, error) {
	if invalidPublicationDependencies(dependencies) {
		return nil, ports.ErrInvalidPublication
	}
	service := &publicationService{
		dependencies: dependencies,
		clock:        func() time.Time { return time.Now().UTC() },
		newID:        uuid.New,
	}
	for _, option := range options {
		if option == nil {
			return nil, ports.ErrInvalidPublication
		}
		if err := option(service); err != nil {
			return nil, err
		}
	}
	return service, nil
}

var _ ports.PublicationService = (*publicationService)(nil)

type archivedEventPayload struct {
	ProblemID        string `json:"problem_id"`
	ProblemVersionID string `json:"problem_version_id"`
	Status           int    `json:"status"`
	Version          int64  `json:"version"`
}

type rolledBackEventPayload struct {
	ProblemID             string `json:"problem_id"`
	ProblemVersionID      string `json:"problem_version_id"`
	RestoredFromVersionID string `json:"restored_from_version_id"`
	Status                int    `json:"status"`
	Version               int64  `json:"version"`
}

func (service *publicationService) Archive(
	ctx context.Context,
	command ports.ArchiveCommand,
) (entity.ProblemAggregate, error) {
	return service.changeStatus(
		ctx,
		command.ProblemID,
		command.ExpectedVersion,
		command.Reason,
		problemcontract.StatusPublished,
		problemcontract.StatusArchived,
		problemArchivedEventV1,
	)
}

func (service *publicationService) Restore(
	ctx context.Context,
	command ports.RestoreCommand,
) (entity.ProblemAggregate, error) {
	return service.changeStatus(
		ctx,
		command.ProblemID,
		command.ExpectedVersion,
		command.Reason,
		problemcontract.StatusArchived,
		problemcontract.StatusPublished,
		problemRestoredEventV1,
	)
}

func (service *publicationService) changeStatus(
	ctx context.Context,
	problemID uuid.UUID,
	expectedVersion int64,
	reason string,
	fromStatus int,
	toStatus int,
	eventType string,
) (entity.ProblemAggregate, error) {
	if service == nil || invalidPublicationDependencies(service.dependencies) ||
		service.clock == nil || service.newID == nil || ctx == nil {
		return entity.ProblemAggregate{}, ports.ErrInvalidPublication
	}
	if err := ctx.Err(); err != nil {
		return entity.ProblemAggregate{}, err
	}
	reason, err := validateProblemStatusCommand(problemID, expectedVersion, reason)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	actorUserID, actorSessionID, err := publicationActor(ctx)
	if err != nil {
		return entity.ProblemAggregate{}, err
	}
	ctx = correlation.EnsureContext(ctx)

	var changed entity.ProblemAggregate
	transactionErr := service.dependencies.Transactions.Within(ctx, func(txCtx context.Context) error {
		aggregate, err := service.dependencies.Repository.LockAggregate(txCtx, problemID)
		if err != nil {
			return fmt.Errorf("lock problem aggregate for status change: %w", err)
		}
		if err := aggregate.Validate(); err != nil {
			return err
		}
		if aggregate.Version != expectedVersion {
			return ports.ErrPublicationConflict
		}
		if aggregate.Status != fromStatus {
			if aggregate.Status == problemcontract.StatusArchived {
				return entity.ErrProblemArchived
			}
			return ports.ErrPublicationConflict
		}
		if aggregate.Current == nil {
			return entity.ErrProblemArchived
		}
		if err := service.dependencies.Authorizer.AuthorizeArchive(txCtx, aggregate); err != nil {
			return errors.Join(ports.ErrPublicationDenied, err)
		}
		changedAt, err := service.timestamp()
		if err != nil {
			return err
		}
		updated, err := service.dependencies.Repository.ChangeStatus(
			txCtx,
			problemID,
			expectedVersion,
			fromStatus,
			toStatus,
			changedAt,
		)
		if err != nil {
			return fmt.Errorf("change problem status: %w", err)
		}
		if !sameStableProblemAggregate(updated, aggregate) ||
			updated.Version != aggregate.Version+1 ||
			updated.Status != toStatus ||
			updated.Current == nil ||
			updated.Current.SourceID != aggregate.Current.SourceID ||
			updated.Current.SourceKind != aggregate.Current.SourceKind ||
			updated.Current.SourceChecksum != aggregate.Current.SourceChecksum ||
			updated.Current.ArtifactID != aggregate.Current.ArtifactID ||
			updated.Current.ProblemVersionID == aggregate.Current.ProblemVersionID ||
			!updated.UpdatedAt.Equal(changedAt) {
			return entity.ErrInvalidProblemAggregate
		}
		if err := updated.Validate(); err != nil {
			return err
		}
		eventID, err := service.identifier()
		if err != nil {
			return err
		}
		payloadJSON, err := json.Marshal(archivedEventPayload{
			ProblemID:        updated.ID.String(),
			ProblemVersionID: updated.Current.ProblemVersionID.String(),
			Status:           updated.Status,
			Version:          updated.Version,
		})
		if err != nil {
			return fmt.Errorf("encode problem status event: %w", err)
		}
		if _, err := service.dependencies.Audit.Append(txCtx, audit.Entry{
			ID:             eventID,
			ActorUserID:    &actorUserID,
			ActorSessionID: &actorSessionID,
			Action:         eventType,
			Resource:       problemAggregateType,
			ResourceID:     updated.ID.String(),
			Reason:         reason,
			Before: map[string]any{
				"status":  aggregate.Status,
				"version": aggregate.Version,
			},
			After: map[string]any{
				"status":  updated.Status,
				"version": updated.Version,
			},
			CorrelationID: correlation.FromContext(txCtx),
			OccurredAt:    changedAt,
		}); err != nil {
			return fmt.Errorf("append problem status audit: %w", err)
		}
		if err := service.dependencies.Outbox.Append(txCtx, eventing.Event{
			ID:               eventID,
			Type:             eventType,
			AggregateType:    problemAggregateType,
			AggregateID:      updated.ID,
			AggregateVersion: updated.Version,
			CorrelationID:    correlation.FromContext(txCtx),
			Payload:          payloadJSON,
			OccurredAt:       changedAt,
		}); err != nil {
			return fmt.Errorf("append problem status event: %w", err)
		}
		changed = updated
		return nil
	})
	if transactionErr != nil {
		return entity.ProblemAggregate{}, transactionErr
	}
	logger.FromContext(ctx).Info(
		"problem status changed",
		zap.String("problem_id", changed.ID.String()),
		zap.Int("status", changed.Status),
		zap.Int64("version", changed.Version),
	)
	return changed, nil
}

func (service *publicationService) Rollback(
	ctx context.Context,
	command ports.RollbackCommand,
) (ports.RollbackResult, error) {
	if service == nil || invalidPublicationDependencies(service.dependencies) ||
		service.clock == nil || service.newID == nil || ctx == nil {
		return ports.RollbackResult{}, ports.ErrInvalidPublication
	}
	if err := ctx.Err(); err != nil {
		return ports.RollbackResult{}, err
	}
	reason, err := validateRollbackCommand(command)
	if err != nil {
		return ports.RollbackResult{}, err
	}
	actorUserID, actorSessionID, err := publicationActor(ctx)
	if err != nil {
		return ports.RollbackResult{}, err
	}
	ctx = correlation.EnsureContext(ctx)

	var result ports.RollbackResult
	transactionErr := service.dependencies.Transactions.Within(ctx, func(txCtx context.Context) error {
		aggregate, err := service.dependencies.Repository.LockAggregate(txCtx, command.ProblemID)
		if err != nil {
			return fmt.Errorf("lock problem aggregate for rollback: %w", err)
		}
		if err := aggregate.Validate(); err != nil {
			return err
		}
		if aggregate.Version != command.ExpectedVersion {
			return ports.ErrPublicationConflict
		}
		if aggregate.Current == nil {
			return ports.ErrPublicationNotFound
		}
		if err := service.dependencies.Authorizer.AuthorizeArchive(txCtx, aggregate); err != nil {
			return errors.Join(ports.ErrPublicationDenied, err)
		}
		rolledBackAt, err := service.timestamp()
		if err != nil {
			return err
		}
		newVersionID, err := service.identifier()
		if err != nil {
			return err
		}
		updated, err := service.dependencies.Repository.Rollback(
			txCtx,
			command.ProblemID,
			command.ProblemVersionID,
			command.ExpectedVersion,
			newVersionID,
			actorUserID,
			rolledBackAt,
		)
		if err != nil {
			return fmt.Errorf("rollback problem version: %w", err)
		}
		if !sameStableProblemAggregate(updated, aggregate) ||
			updated.Version != aggregate.Version+1 ||
			updated.Status != aggregate.Status ||
			updated.Current == nil || updated.Current.ProblemVersionID != newVersionID ||
			updated.UpdatedAt.Before(rolledBackAt) {
			return entity.ErrInvalidProblemAggregate
		}
		if err := updated.Validate(); err != nil {
			return err
		}
		eventID, err := service.identifier()
		if err != nil {
			return err
		}
		payload, err := json.Marshal(rolledBackEventPayload{
			ProblemID:             updated.ID.String(),
			ProblemVersionID:      newVersionID.String(),
			RestoredFromVersionID: command.ProblemVersionID.String(),
			Status:                updated.Status,
			Version:               updated.Version,
		})
		if err != nil {
			return fmt.Errorf("encode problem rollback event: %w", err)
		}
		if _, err := service.dependencies.Audit.Append(txCtx, audit.Entry{
			ID:             eventID,
			ActorUserID:    &actorUserID,
			ActorSessionID: &actorSessionID,
			Action:         problemRolledBackEventV1,
			Resource:       problemAggregateType,
			ResourceID:     updated.ID.String(),
			Reason:         reason,
			Before: map[string]any{
				"status":  aggregate.Status,
				"version": aggregate.Version,
			},
			After: map[string]any{
				"status":                   updated.Status,
				"version":                  updated.Version,
				"problem_version_id":       newVersionID.String(),
				"restored_from_version_id": command.ProblemVersionID.String(),
			},
			CorrelationID: correlation.FromContext(txCtx),
			OccurredAt:    rolledBackAt,
		}); err != nil {
			return fmt.Errorf("append problem rollback audit: %w", err)
		}
		if err := service.dependencies.Outbox.Append(txCtx, eventing.Event{
			ID:               eventID,
			Type:             problemRolledBackEventV1,
			AggregateType:    problemAggregateType,
			AggregateID:      updated.ID,
			AggregateVersion: updated.Version,
			CorrelationID:    correlation.FromContext(txCtx),
			Payload:          payload,
			OccurredAt:       rolledBackAt,
		}); err != nil {
			return fmt.Errorf("append problem rollback event: %w", err)
		}
		result = ports.RollbackResult{
			ProblemID:             updated.ID,
			ProblemVersionID:      newVersionID,
			RestoredFromVersionID: command.ProblemVersionID,
			Version:               updated.Version,
			Status:                updated.Status,
			SavedAt:               rolledBackAt.UTC(),
		}
		return nil
	})
	if transactionErr != nil {
		return ports.RollbackResult{}, transactionErr
	}
	logger.FromContext(ctx).Info(
		"problem version rolled back",
		zap.String("problem_id", result.ProblemID.String()),
		zap.String("problem_version_id", result.ProblemVersionID.String()),
		zap.String("restored_from_version_id", result.RestoredFromVersionID.String()),
		zap.Int64("version", result.Version),
	)
	return result, nil
}

func validateRollbackCommand(command ports.RollbackCommand) (string, error) {
	if command.ProblemID == uuid.Nil || command.ProblemVersionID == uuid.Nil ||
		command.ExpectedVersion < 1 {
		return "", ports.ErrInvalidPublication
	}
	return normalizePublicationReason(command.Reason)
}

func validateProblemStatusCommand(problemID uuid.UUID, expectedVersion int64, reason string) (string, error) {
	if problemID == uuid.Nil || expectedVersion < 1 {
		return "", ports.ErrInvalidPublication
	}
	return normalizePublicationReason(reason)
}

func normalizePublicationReason(value string) (string, error) {
	normalized := strings.TrimSpace(value)
	if normalized == "" || !utf8.ValidString(normalized) ||
		strings.IndexByte(normalized, 0) >= 0 ||
		len(normalized) > problemcontract.MaximumPublicationReasonBytes {
		return "", ports.ErrInvalidPublication
	}
	return normalized, nil
}

func publicationActor(ctx context.Context) (uuid.UUID, uuid.UUID, error) {
	userID, userOK := authctx.UserID(ctx)
	sessionID, sessionOK := authctx.SessionID(ctx)
	if !userOK || !sessionOK || userID == uuid.Nil || sessionID == uuid.Nil {
		return uuid.Nil, uuid.Nil, ports.ErrPublicationDenied
	}
	return userID, sessionID, nil
}

// sameStableProblemAggregate compares fields that version transitions are
// never allowed to mutate. UpdatedAt is intentionally excluded because Ent's
// time mixin advances it with the successful CAS update.
func sameStableProblemAggregate(
	current entity.ProblemAggregate,
	previous entity.ProblemAggregate,
) bool {
	return current.ID == previous.ID &&
		current.AuthorID == previous.AuthorID &&
		current.CreatedAt.Equal(previous.CreatedAt) &&
		!current.UpdatedAt.Before(previous.UpdatedAt)
}

func (service *publicationService) timestamp() (time.Time, error) {
	value := service.clock().UTC()
	if value.IsZero() {
		return time.Time{}, ports.ErrInvalidPublication
	}
	return value, nil
}

func (service *publicationService) identifier() (uuid.UUID, error) {
	value := service.newID()
	if value == uuid.Nil {
		return uuid.Nil, ports.ErrInvalidPublication
	}
	return value, nil
}

func invalidPublicationDependencies(dependencies PublicationDependencies) bool {
	return nilDependency(dependencies.Transactions) ||
		nilDependency(dependencies.Repository) ||
		nilDependency(dependencies.Authorizer) ||
		nilDependency(dependencies.Audit) ||
		nilDependency(dependencies.Outbox)
}

func nilDependency(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}
