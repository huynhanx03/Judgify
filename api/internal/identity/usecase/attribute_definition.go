package usecase

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/go-common/pkg/common/tx"
	d "github.com/huynhanx03/go-common/pkg/dto"
	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/identity/attributevalue"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/correlation"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	logging "github.com/huynhanx03/judgify/internal/platform/logging"
	"github.com/huynhanx03/judgify/internal/ports"
	"go.uber.org/zap"
)

type attributeDefinitionService struct {
	repository   ports.AttributeDefinitionRepository
	cache        ports.AttributeDefinitionCache
	transactions tx.Manager
	audit        audit.Appender
	outbox       eventing.OutboxAppender
}

func NewAttributeDefinitionService(
	repository ports.AttributeDefinitionRepository,
	cache ports.AttributeDefinitionCache,
	transactions tx.Manager,
	auditAppender audit.Appender,
	outboxAppender eventing.OutboxAppender,
) ports.AttributeDefinitionService {
	return &attributeDefinitionService{
		repository:   repository,
		cache:        cache,
		transactions: transactions,
		audit:        auditAppender,
		outbox:       outboxAppender,
	}
}

func (service *attributeDefinitionService) Find(
	ctx context.Context,
	options *d.QueryOptions,
) (*d.Paginated[*dto.AttributeDefinitionResponse], error) {
	result, err := service.repository.Find(ctx, options)
	if err != nil {
		return nil, err
	}
	return d.MapPaginated(result, ToAttributeDefinitionResponse), nil
}

func (service *attributeDefinitionService) Get(
	ctx context.Context,
	id uuid.UUID,
) (*dto.AttributeDefinitionResponse, error) {
	if service == nil || service.repository == nil || service.cache == nil || id == uuid.Nil {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid attribute definition id", nil)
	}
	definition, err := service.cache.Get(ctx, id, func(loadCtx context.Context) (*entity.AttributeDefinition, error) {
		return service.repository.Get(loadCtx, id)
	})
	if err != nil {
		return nil, err
	}
	return ToAttributeDefinitionResponse(definition), nil
}

func (service *attributeDefinitionService) Create(
	ctx context.Context,
	request *dto.CreateAttributeDefinitionRequest,
) (*dto.AttributeDefinitionResponse, error) {
	if err := service.validateMutationContext(ctx); err != nil {
		return nil, err
	}
	if request == nil || request.CommandID == uuid.Nil {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid attribute definition command", nil)
	}
	request.Label = strings.TrimSpace(request.Label)
	request.Description = strings.TrimSpace(request.Description)
	request.Reason = strings.TrimSpace(request.Reason)
	actorID, actorOK := authctx.UserID(ctx)
	sessionID, sessionOK := authctx.SessionID(ctx)
	if !actorOK || !sessionOK {
		return nil, apperr.New(apperr.CodeUnauthorized, "authentication required", nil)
	}
	definition := entity.AttributeDefinition{
		Kind:         "custom",
		Required:     request.Required,
		StatusID:     constant.AttributeStatusActiveID,
		Version:      1,
		DataType:     entity.AttributeValueType(request.DataType),
		Label:        request.Label,
		Description:  request.Description,
		Visibility:   entity.AttributeVisibility(request.Visibility),
		UserEditable: request.UserEditable,
		DisplayOrder: request.DisplayOrder,
	}
	var err error
	definition.Validation, err = canonicalAttributeValidation(request.Validation)
	if err != nil || request.Reason == "" || validateAttributeDefinition(definition) != nil {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid attribute definition", err)
	}
	requestHash, err := attributeDefinitionCommandHash("create", request.CommandID, uuid.Nil, 0, request.Reason, request)
	if err != nil {
		return nil, err
	}
	ctx = correlation.EnsureContext(ctx)
	if response, found, err := service.replay(ctx, request.CommandID, "create", requestHash); err != nil || found {
		return response, err
	}

	err = service.transactions.DoInTx(ctx, func(txCtx context.Context) error {
		if err := service.repository.Create(txCtx, &definition); err != nil {
			return err
		}
		now := time.Now().UTC()
		auditID, err := service.audit.Append(txCtx, audit.Entry{
			ActorUserID: &actorID, ActorSessionID: &sessionID,
			Action:   "identity.attribute_definition.create",
			Resource: "identity.attribute_definition", ResourceID: definition.ID.String(),
			Reason: request.Reason, Before: map[string]any{}, After: attributeDefinitionAudit(&definition),
			OccurredAt: now,
		})
		if err != nil {
			return err
		}
		return service.appendEvent(txCtx, request.CommandID, requestHash, auditID, "create", &definition, now)
	})
	if err != nil {
		if response, found, replayErr := service.replay(ctx, request.CommandID, "create", requestHash); replayErr != nil || found {
			return response, replayErr
		}
		return nil, err
	}
	if err := service.cache.Invalidate(ctx, definition.ID); err != nil {
		return nil, err
	}
	logging.FromContext(ctx).Info("attribute definition created", zap.String("attribute_definition_id", definition.ID.String()))
	return ToAttributeDefinitionResponse(&definition), nil
}

func (service *attributeDefinitionService) Update(
	ctx context.Context,
	id uuid.UUID,
	request *dto.UpdateAttributeDefinitionRequest,
) (*dto.AttributeDefinitionResponse, error) {
	if err := service.validateMutationContext(ctx); err != nil {
		return nil, err
	}
	if request == nil || id == uuid.Nil || request.CommandID == uuid.Nil ||
		request.ExpectedVersion < 1 || strings.TrimSpace(request.Reason) == "" {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid attribute definition command", nil)
	}
	request.Reason = strings.TrimSpace(request.Reason)
	if request.Label != nil {
		*request.Label = strings.TrimSpace(*request.Label)
	}
	if request.Description != nil {
		*request.Description = strings.TrimSpace(*request.Description)
	}
	actorID, actorOK := authctx.UserID(ctx)
	sessionID, sessionOK := authctx.SessionID(ctx)
	if !actorOK || !sessionOK {
		return nil, apperr.New(apperr.CodeUnauthorized, "authentication required", nil)
	}
	var err error
	if len(request.Validation) > 0 {
		request.Validation, err = canonicalAttributeValidation(request.Validation)
		if err != nil {
			return nil, apperr.New(apperr.CodeBadRequest, "invalid attribute validation", err)
		}
	}
	requestHash, err := attributeDefinitionCommandHash(
		"update", request.CommandID, id, request.ExpectedVersion, request.Reason, request,
	)
	if err != nil {
		return nil, err
	}
	ctx = correlation.EnsureContext(ctx)
	if response, found, replayErr := service.replay(ctx, request.CommandID, "update", requestHash); replayErr != nil || found {
		return response, replayErr
	}
	before, err := service.repository.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if before.Version != request.ExpectedVersion || before.StatusID != constant.AttributeStatusActiveID {
		return nil, attributeVersionConflict(before.Version)
	}
	if before.Kind == "system" && request.Required != nil && !*request.Required {
		return nil, apperr.New(apperr.CodeConflict, "system profile attribute must remain required", nil)
	}
	updated := *before
	updated.Validation = append([]byte(nil), before.Validation...)
	if request.DataType != nil {
		nextType := entity.AttributeValueType(*request.DataType)
		if nextType != before.DataType {
			count, countErr := service.repository.CountValues(ctx, id)
			if countErr != nil {
				return nil, countErr
			}
			if count > 0 {
				return nil, apperr.New(apperr.CodeConflict, "attribute type cannot change while values exist", nil).
					WithDetails(map[string]any{"reason": "attribute_type_has_values", "value_count": count})
			}
			updated.DataType = nextType
		}
	}
	if request.Label != nil {
		updated.Label = *request.Label
	}
	if request.Description != nil {
		updated.Description = *request.Description
	}
	if request.Visibility != nil {
		updated.Visibility = entity.AttributeVisibility(*request.Visibility)
	}
	if request.UserEditable != nil {
		updated.UserEditable = *request.UserEditable
	}
	if request.DisplayOrder != nil {
		updated.DisplayOrder = *request.DisplayOrder
	}
	if request.Required != nil {
		updated.Required = *request.Required
	}
	if len(request.Validation) > 0 {
		updated.Validation = append([]byte(nil), request.Validation...)
	}
	if validateAttributeDefinition(updated) != nil {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid attribute definition", nil)
	}
	err = service.transactions.DoInTx(ctx, func(txCtx context.Context) error {
		if err := service.repository.Update(txCtx, &updated, request.ExpectedVersion); err != nil {
			return err
		}
		now := time.Now().UTC()
		auditID, err := service.audit.Append(txCtx, audit.Entry{
			ActorUserID: &actorID, ActorSessionID: &sessionID,
			Action:   "identity.attribute_definition.update",
			Resource: "identity.attribute_definition", ResourceID: id.String(),
			Reason: request.Reason, Before: attributeDefinitionAudit(before),
			After: attributeDefinitionAudit(&updated), OccurredAt: now,
		})
		if err != nil {
			return err
		}
		return service.appendEvent(txCtx, request.CommandID, requestHash, auditID, "update", &updated, now)
	})
	if err != nil {
		if response, found, replayErr := service.replay(ctx, request.CommandID, "update", requestHash); replayErr != nil || found {
			return response, replayErr
		}
		if errors.Is(err, ports.ErrAttributeDefinitionVersionConflict) {
			return nil, attributeVersionConflict(request.ExpectedVersion)
		}
		return nil, err
	}
	if err := service.cache.Invalidate(ctx, id); err != nil {
		return nil, err
	}
	return ToAttributeDefinitionResponse(&updated), nil
}

func (service *attributeDefinitionService) Archive(
	ctx context.Context,
	id uuid.UUID,
	expectedVersion int64,
	commandID uuid.UUID,
	reason string,
) (*dto.AttributeDefinitionResponse, error) {
	if err := service.validateMutationContext(ctx); err != nil {
		return nil, err
	}
	if id == uuid.Nil || expectedVersion < 1 || commandID == uuid.Nil || strings.TrimSpace(reason) == "" {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid attribute archive command", nil)
	}
	reason = strings.TrimSpace(reason)
	actorID, actorOK := authctx.UserID(ctx)
	sessionID, sessionOK := authctx.SessionID(ctx)
	if !actorOK || !sessionOK {
		return nil, apperr.New(apperr.CodeUnauthorized, "authentication required", nil)
	}
	requestHash, err := attributeDefinitionCommandHash("archive", commandID, id, expectedVersion, reason, struct{}{})
	if err != nil {
		return nil, err
	}
	ctx = correlation.EnsureContext(ctx)
	if response, found, replayErr := service.replay(ctx, commandID, "archive", requestHash); replayErr != nil || found {
		return response, replayErr
	}
	before, err := service.repository.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if before.Version != expectedVersion || before.StatusID != constant.AttributeStatusActiveID {
		return nil, attributeVersionConflict(before.Version)
	}
	var updated *entity.AttributeDefinition
	err = service.transactions.DoInTx(ctx, func(txCtx context.Context) error {
		var updateErr error
		updated, updateErr = service.repository.Archive(txCtx, id, expectedVersion)
		if updateErr != nil {
			return updateErr
		}
		now := time.Now().UTC()
		auditID, updateErr := service.audit.Append(txCtx, audit.Entry{
			ActorUserID: &actorID, ActorSessionID: &sessionID,
			Action:   "identity.attribute_definition.archive",
			Resource: "identity.attribute_definition", ResourceID: id.String(),
			Reason: reason, Before: attributeDefinitionAudit(before),
			After: attributeDefinitionAudit(updated), OccurredAt: now,
		})
		if updateErr != nil {
			return updateErr
		}
		return service.appendEvent(txCtx, commandID, requestHash, auditID, "archive", updated, now)
	})
	if err != nil {
		if response, found, replayErr := service.replay(ctx, commandID, "archive", requestHash); replayErr != nil || found {
			return response, replayErr
		}
		if errors.Is(err, ports.ErrAttributeDefinitionVersionConflict) {
			return nil, attributeVersionConflict(expectedVersion)
		}
		return nil, err
	}
	if err := service.cache.Invalidate(ctx, id); err != nil {
		return nil, err
	}
	return ToAttributeDefinitionResponse(updated), nil
}

func (service *attributeDefinitionService) validateMutationContext(ctx context.Context) error {
	if service == nil || service.repository == nil || service.cache == nil ||
		service.transactions == nil || service.audit == nil || service.outbox == nil ||
		ctx == nil || ctx.Err() != nil {
		return apperr.New(apperr.CodeInternalServer, "attribute definition service unavailable", nil)
	}
	return nil
}

func (service *attributeDefinitionService) replay(
	ctx context.Context,
	commandID uuid.UUID,
	action string,
	requestHash [sha256.Size]byte,
) (*dto.AttributeDefinitionResponse, bool, error) {
	receipt, found, err := service.repository.LoadCommandReceipt(ctx, commandID)
	if err != nil || !found {
		return nil, found, err
	}
	var payload struct {
		CommandID   string                           `json:"command_id"`
		Action      string                           `json:"action"`
		RequestHash string                           `json:"request_hash"`
		Definition  *dto.AttributeDefinitionResponse `json:"definition"`
	}
	if json.Unmarshal(receipt.Payload, &payload) != nil ||
		payload.CommandID != commandID.String() || payload.Action != action ||
		payload.RequestHash != hex.EncodeToString(requestHash[:]) ||
		payload.Definition == nil || payload.Definition.ID == uuid.Nil {
		return nil, true, ports.ErrAttributeDefinitionVersionConflict
	}
	expectedEvent := "identity.attribute_definition." + action + "d.v1"
	if action == "update" {
		expectedEvent = "identity.attribute_definition.updated.v1"
	}
	if receipt.EventType != expectedEvent {
		return nil, true, ports.ErrAttributeDefinitionVersionConflict
	}
	return payload.Definition, true, nil
}

func (service *attributeDefinitionService) appendEvent(
	ctx context.Context,
	commandID uuid.UUID,
	requestHash [sha256.Size]byte,
	auditID uuid.UUID,
	action string,
	definition *entity.AttributeDefinition,
	now time.Time,
) error {
	eventName := map[string]string{
		"create": "created", "update": "updated", "archive": "archived",
	}[action]
	payload, err := json.Marshal(map[string]any{
		"command_id": commandID.String(), "audit_id": auditID.String(),
		"definition_id": definition.ID.String(), "action": action,
		"request_hash": hex.EncodeToString(requestHash[:]),
		"definition":   ToAttributeDefinitionResponse(definition),
	})
	if err != nil {
		return err
	}
	return service.outbox.Append(ctx, eventing.Event{
		ID: commandID, Type: "identity.attribute_definition." + eventName + ".v1",
		AggregateType: "attribute_definition", AggregateID: definition.ID,
		AggregateVersion: definition.Version, Payload: payload, OccurredAt: now,
	})
}

func validateAttributeDefinition(definition entity.AttributeDefinition) error {
	if definition.ID != uuid.Nil && definition.ID.Version() != 7 ||
		(definition.Kind != "system" && definition.Kind != "custom") ||
		(definition.StatusID != constant.AttributeStatusActiveID && definition.StatusID != constant.AttributeStatusArchivedID) ||
		definition.Version < 1 || strings.TrimSpace(definition.Label) != definition.Label ||
		len(definition.Label) < 2 || len(definition.Label) > 128 ||
		len(definition.Description) > 1024 || definition.DisplayOrder < 0 || definition.DisplayOrder > 10000 ||
		(definition.Required && (definition.Visibility == entity.AttributeVisibilityAdmin || !definition.UserEditable)) ||
		attributevalue.ValidateDefinition(definition) != nil {
		return fmt.Errorf("invalid attribute definition")
	}
	return nil
}

func canonicalAttributeValidation(value json.RawMessage) (json.RawMessage, error) {
	if len(value) == 0 || len(value) > 8<<10 || !json.Valid(value) {
		return nil, fmt.Errorf("invalid attribute validation document")
	}
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	var document map[string]any
	if err := decoder.Decode(&document); err != nil || document == nil {
		return nil, fmt.Errorf("attribute validation must be an object")
	}
	canonical, err := json.Marshal(document)
	if err != nil || len(canonical) > 8<<10 {
		return nil, fmt.Errorf("invalid attribute validation document")
	}
	return canonical, nil
}

func attributeDefinitionAudit(definition *entity.AttributeDefinition) map[string]any {
	if definition == nil {
		return map[string]any{}
	}
	return map[string]any{
		"definition_id": definition.ID.String(),
		"kind":          definition.Kind, "status_id": definition.StatusID, "version": definition.Version,
		"data_type": string(definition.DataType), "visibility": string(definition.Visibility),
		"required":      definition.Required,
		"user_editable": definition.UserEditable, "display_order": definition.DisplayOrder,
	}
}

func attributeDefinitionCommandHash(
	action string,
	commandID uuid.UUID,
	definitionID uuid.UUID,
	expectedVersion int64,
	reason string,
	request any,
) ([sha256.Size]byte, error) {
	payload, err := json.Marshal(struct {
		Action          string    `json:"action"`
		CommandID       uuid.UUID `json:"command_id"`
		DefinitionID    uuid.UUID `json:"definition_id"`
		ExpectedVersion int64     `json:"expected_version"`
		Reason          string    `json:"reason"`
		Request         any       `json:"request"`
	}{action, commandID, definitionID, expectedVersion, reason, request})
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(append([]byte("judgify/identity/attribute-definition-command/v2\x00"), payload...)), nil
}

func attributeVersionConflict(current int64) error {
	return apperr.New(
		apperr.CodeConflict,
		"attribute definition changed; reload and try again",
		ports.ErrAttributeDefinitionVersionConflict,
	).WithDetails(map[string]any{"current_version": current})
}
