package http

import (
	"context"

	"github.com/huynhanx03/go-common/pkg/common/apperr"

	"github.com/huynhanx03/judgify/internal/authctx"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	"github.com/huynhanx03/judgify/internal/ports"
)

// AuthorizationHandler exposes the persisted capability catalog and the
// caller's effective capabilities.
type AuthorizationHandler interface {
	Catalog(context.Context) (*authorizationCatalogResponse, error)
	ReplaceCatalog(context.Context, *authorizationCatalogReplaceRequest) (*authorizationCatalogResponse, error)
	Me(context.Context) (*effectiveCapabilitiesResponse, error)
}

type authorizationQueryReader interface {
	ports.AuthorizationCatalogReader
	ports.EffectiveCapabilityReader
}

type authorizationHandler struct {
	reader authorizationQueryReader
	writer ports.AuthorizationCatalogWriter
}

func NewAuthorizationHandler(reader authorizationQueryReader) AuthorizationHandler {
	writer, _ := reader.(ports.AuthorizationCatalogWriter)
	return &authorizationHandler{reader: reader, writer: writer}
}

func (handler *authorizationHandler) Catalog(ctx context.Context) (*authorizationCatalogResponse, error) {
	result, err := handler.reader.Catalog(ctx)
	return toAuthorizationCatalogResponse(result), err
}

func (handler *authorizationHandler) ReplaceCatalog(
	ctx context.Context,
	request *authorizationCatalogReplaceRequest,
) (*authorizationCatalogResponse, error) {
	if handler == nil || handler.writer == nil || request == nil {
		return nil, apperr.New(apperr.CodeInternalServer, "authorization unavailable", nil)
	}
	resources := make([]dto.AuthorizationCatalogResource, len(request.Resources))
	for index, resource := range request.Resources {
		if resource.DisplayOrder == nil || resource.Active == nil || resource.Actions == nil {
			return nil, apperr.New(apperr.CodeBadRequest, "invalid authorization catalog", nil)
		}
		value := dto.AuthorizationCatalogResource{
			Key: resource.Key, Label: resource.Label, Description: resource.Description,
			DisplayOrder: *resource.DisplayOrder, Active: *resource.Active,
			Actions: make([]dto.AuthorizationCatalogAction, len(*resource.Actions)),
		}
		for actionIndex, action := range *resource.Actions {
			if action.DisplayOrder == nil || action.Active == nil {
				return nil, apperr.New(apperr.CodeBadRequest, "invalid authorization catalog", nil)
			}
			value.Actions[actionIndex] = dto.AuthorizationCatalogAction{
				Key: action.Key, Label: action.Label, Description: action.Description,
				DisplayOrder: *action.DisplayOrder, Active: *action.Active,
			}
		}
		resources[index] = value
	}
	result, err := handler.writer.ReplaceCatalog(ctx, dto.AuthorizationCatalogUpdate{
		ExpectedRevision: request.ExpectedRevision,
		Reason:           request.Reason,
		Resources:        resources,
	})
	return toAuthorizationCatalogResponse(result), err
}

func (handler *authorizationHandler) Me(ctx context.Context) (*effectiveCapabilitiesResponse, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.New(apperr.CodeUnauthorized, "authentication required", nil)
	}
	result, err := handler.reader.EffectiveCapabilities(ctx, userID)
	return toEffectiveCapabilitiesResponse(result), err
}
