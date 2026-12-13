package http

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/http/handler"
	commonrequest "github.com/huynhanx03/go-common/pkg/common/http/request"
	authmiddleware "github.com/huynhanx03/judgify/internal/platform/authmiddleware"
	"github.com/huynhanx03/judgify/pkg/permissions"
)

type MaterialHandlerGroup struct {
	MaterialHandler MaterialHandler
}

func (group *MaterialHandlerGroup) RegisterPublic(routes *gin.RouterGroup) {
	materials := routes.Group("/materials")
	materials.POST("/find", handler.Wrap(group.MaterialHandler.FindForPublic))
	materials.GET("/:id", handler.Wrap(group.MaterialHandler.GetPublic))
	materials.GET("/:id/related", handler.Wrap(group.MaterialHandler.Related))
	materials.POST("/:id/views", handler.Wrap(group.MaterialHandler.RecordView))
}

func (group *MaterialHandlerGroup) RegisterProtected(routes *gin.RouterGroup, checker *authmiddleware.AuthorizationChecker) {
	materials := routes.Group("/admin/materials")
	materials.POST("/find", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopeRead), handler.Wrap(group.MaterialHandler.FindForAdmin))
	materials.GET("/:id", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopeRead), handler.Wrap(group.MaterialHandler.GetAdmin))
	materials.GET("/:id/versions", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopeRead), handler.Wrap(group.MaterialHandler.FindVersions))
	materials.GET("/:id/versions/:version_id", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopeRead), handler.Wrap(group.MaterialHandler.GetVersion))
	materials.POST("", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopeCreate), captureMaterialCommandID(), handler.Wrap(group.MaterialHandler.Create))
	materials.PUT("/:id", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopeUpdate), captureMaterialCommandID(), handler.Wrap(group.MaterialHandler.Save))
	materials.POST("/:id/archive", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopeArchive), captureMaterialCommandID(), handler.Wrap(group.MaterialHandler.Archive))
	materials.POST("/:id/restore", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopePublish), captureMaterialCommandID(), handler.Wrap(group.MaterialHandler.Restore))
	materials.POST("/:id/rollback", checker.RequirePermission(permissions.ResourceKeyMaterial, permissions.PermissionScopeRollback), captureMaterialCommandID(), handler.Wrap(group.MaterialHandler.Rollback))
}

type materialCommandIDContextKey struct{}

func captureMaterialCommandID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := commonrequest.ParseCanonicalUUIDIdempotencyKey(c.Request.Header)
		if err == nil {
			ctx := context.WithValue(c.Request.Context(), materialCommandIDContextKey{}, id)
			c.Request = c.Request.WithContext(ctx)
		}
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

func materialCommandID(ctx context.Context) (uuid.UUID, error) {
	id, ok := ctx.Value(materialCommandIDContextKey{}).(uuid.UUID)
	if !ok || id == uuid.Nil {
		return uuid.Nil, errInvalidMaterialRequest
	}
	return id, nil
}
