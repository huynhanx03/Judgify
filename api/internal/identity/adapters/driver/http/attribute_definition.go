package http

import (
	"context"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/go-common/pkg/common/http/handler"
	d "github.com/huynhanx03/go-common/pkg/dto"
	"github.com/huynhanx03/judgify/internal/ports"
)

type AttributeDefinitionHandler interface {
	Find(context.Context, *d.QueryOptions) (*d.Paginated[*attributeDefinitionResponse], error)
	Get(context.Context, *getAttributeDefinitionRequest) (*attributeDefinitionResponse, error)
	Create(context.Context, *createAttributeDefinitionRequest) (*attributeDefinitionResponse, error)
	Update(context.Context, *updateAttributeDefinitionRequest) (*attributeDefinitionResponse, error)
	Archive(context.Context, *archiveAttributeDefinitionRequest) (*attributeDefinitionResponse, error)
}

type attributeDefinitionHandler struct {
	handler.BaseHandler
	service ports.AttributeDefinitionService
}

func NewAttributeDefinitionHandler(service ports.AttributeDefinitionService) AttributeDefinitionHandler {
	return &attributeDefinitionHandler{service: service}
}

func (h *attributeDefinitionHandler) Find(
	ctx context.Context,
	request *d.QueryOptions,
) (*d.Paginated[*attributeDefinitionResponse], error) {
	result, err := h.service.Find(ctx, request)
	return toAttributeDefinitionPage(result), err
}

func (h *attributeDefinitionHandler) Get(
	ctx context.Context,
	request *getAttributeDefinitionRequest,
) (*attributeDefinitionResponse, error) {
	input, err := toGetAttributeDefinitionRequest(request)
	if err != nil || input == nil {
		return nil, apperr.New(apperr.CodeParamInvalid, "attribute definition id is required", err)
	}
	result, err := h.service.Get(ctx, input.ID)
	return toAttributeDefinitionResponse(result), err
}

func (h *attributeDefinitionHandler) Create(
	ctx context.Context,
	request *createAttributeDefinitionRequest,
) (*attributeDefinitionResponse, error) {
	input, err := toCreateAttributeDefinitionRequest(request)
	if err != nil || input == nil {
		return nil, apperr.New(apperr.CodeParamInvalid, "attribute definition command is required", err)
	}
	if err := requireAttributeCommandID(ctx, input.CommandID); err != nil {
		return nil, err
	}
	result, err := h.service.Create(ctx, input)
	return toAttributeDefinitionResponse(result), err
}

func (h *attributeDefinitionHandler) Update(
	ctx context.Context,
	request *updateAttributeDefinitionRequest,
) (*attributeDefinitionResponse, error) {
	input, err := toUpdateAttributeDefinitionRequest(request)
	if err != nil || input == nil {
		return nil, apperr.New(apperr.CodeParamInvalid, "attribute definition command is required", err)
	}
	if err := requireAttributeCommandID(ctx, input.CommandID); err != nil {
		return nil, err
	}
	result, err := h.service.Update(ctx, input.ID, input)
	return toAttributeDefinitionResponse(result), err
}

func (h *attributeDefinitionHandler) Archive(
	ctx context.Context,
	request *archiveAttributeDefinitionRequest,
) (*attributeDefinitionResponse, error) {
	id, commandID, version, reason, err := toArchiveAttributeDefinitionRequest(request)
	if err != nil {
		return nil, apperr.New(apperr.CodeParamInvalid, "attribute archive command is required", err)
	}
	if err := requireAttributeCommandID(ctx, commandID); err != nil {
		return nil, err
	}
	result, err := h.service.Archive(ctx, id, version, commandID, reason)
	return toAttributeDefinitionResponse(result), err
}

func requireAttributeCommandID(ctx context.Context, bodyID uuid.UUID) error {
	headerID, ok := identityCommandID(ctx)
	if !ok || bodyID == uuid.Nil || headerID != bodyID {
		return apperr.New(apperr.CodeParamInvalid, "one matching canonical idempotency key is required", nil)
	}
	return nil
}

var _ AttributeDefinitionHandler = (*attributeDefinitionHandler)(nil)
