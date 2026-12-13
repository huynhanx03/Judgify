package http

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	commonhandler "github.com/huynhanx03/go-common/pkg/common/http/handler"
	commonrequest "github.com/huynhanx03/go-common/pkg/common/http/request"
	"github.com/huynhanx03/go-common/pkg/common/http/response"
	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/notification/contract"
	"github.com/huynhanx03/judgify/internal/notification/usecase"
	authmiddleware "github.com/huynhanx03/judgify/internal/platform/authmiddleware"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/pkg/permissions"
)

type CampaignHandler struct {
	service ports.CampaignService
}

func NewCampaignHandler(service ports.CampaignService) (*CampaignHandler, error) {
	if service == nil {
		return nil, ports.ErrInvalidRequest
	}
	return &CampaignHandler{service: service}, nil
}

func (handler *CampaignHandler) RegisterProtected(
	router *gin.RouterGroup,
	permissionChecker *authmiddleware.AuthorizationChecker,
) {
	if router == nil || permissionChecker == nil {
		return
	}
	compose := permissionChecker.RequirePermission(permissions.ResourceKeyNotification, permissions.PermissionScopeCompose)
	read := permissionChecker.RequirePermission(permissions.ResourceKeyNotification, permissions.PermissionScopeReadDelivery)
	admin := router.Group("/admin/notification-campaigns")
	admin.Use(noStore)
	admin.GET("", compose, commonhandler.Wrap(handler.Find))
	admin.POST("", compose, commonhandler.Wrap(handler.Create))
	admin.GET("/:id", compose, commonhandler.Wrap(handler.Get))
	admin.PUT("/:id", compose, commonhandler.Wrap(handler.Update))
	admin.POST("/:id/schedule", compose, commonhandler.Wrap(handler.Schedule))
	admin.POST("/:id/cancel", compose, commonhandler.Wrap(handler.Cancel))
	admin.GET("/:id/interactions", read, commonhandler.Wrap(handler.FindInteractions))
	router.POST("/notifications/campaigns/:id/interactions", commonhandler.Wrap(handler.RecordInteraction))
}

func (handler *CampaignHandler) Create(ctx context.Context, request *contract.CreateCampaignRequest) (*contract.CampaignResponse, error) {
	actorID, err := campaignActor(ctx)
	if err != nil {
		return nil, err
	}
	return handler.service.Create(ctx, actorID, request)
}

func (handler *CampaignHandler) Update(ctx context.Context, request *contract.UpdateCampaignRequest) (*contract.CampaignResponse, error) {
	actorID, err := campaignActor(ctx)
	if err != nil {
		return nil, err
	}
	return handler.service.Update(ctx, actorID, request)
}

func (handler *CampaignHandler) Get(ctx context.Context, request *contract.CampaignIDRequest) (*contract.CampaignResponse, error) {
	return handler.service.Get(ctx, request.ID)
}

func (handler *CampaignHandler) Find(ctx context.Context, request *contract.CampaignListRequest) (*contract.CampaignListResponse, error) {
	return handler.service.Find(ctx, request)
}

func (handler *CampaignHandler) Schedule(ctx context.Context, request *contract.ScheduleCampaignRequest) (*contract.CampaignScheduleResponse, error) {
	actorID, err := campaignActor(ctx)
	if err != nil {
		return nil, err
	}
	return handler.service.Schedule(ctx, actorID, request)
}

func (handler *CampaignHandler) Cancel(ctx context.Context, request *contract.CancelCampaignRequest) (*contract.CampaignCancelResponse, error) {
	actorID, err := campaignActor(ctx)
	if err != nil {
		return nil, err
	}
	return handler.service.Cancel(ctx, actorID, request)
}

func (handler *CampaignHandler) RecordInteraction(ctx context.Context, request *contract.RecordCampaignInteractionRequest) (map[string]bool, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, campaignAuthenticationError()
	}
	changed, err := handler.service.RecordInteraction(ctx, userID, request)
	if err != nil {
		return nil, err
	}
	return map[string]bool{"recorded": changed}, nil
}

func (handler *CampaignHandler) FindInteractions(ctx context.Context, request *contract.CampaignInteractionListRequest) (*contract.CampaignInteractionListResponse, error) {
	return handler.service.FindInteractions(ctx, request)
}

func campaignActor(ctx context.Context) (uuid.UUID, error) {
	actorID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, campaignAuthenticationError()
	}
	return actorID, nil
}

func campaignAuthenticationError() error {
	return apperr.New(apperr.CodeUnauthorized, "authentication required", nil)
}

func failCampaignHTTP(c *gin.Context, err error) {
	if c == nil {
		return
	}
	err = usecase.MapCampaignError(err)
	_ = c.Error(err)
	response.ErrorResponse(c, apperr.CodeInternalServer, err)
	c.Abort()
}

func campaignRequest[T any](c *gin.Context) (*T, error) {
	return commonrequest.ParseRequest[T](c)
}
