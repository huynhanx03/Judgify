package server

import (
	"github.com/gin-gonic/gin"
	commonlogger "github.com/huynhanx03/judgify/internal/platform/logging"
)

// requestContextLogger makes the process logger available to application code
// through the request context. Envoy owns access logging at the proxy boundary.
func requestContextLogger(root *commonlogger.Logger) gin.HandlerFunc {
	if root == nil {
		return func(c *gin.Context) { c.Next() }
	}
	requestLogger := root.Named("http")
	return func(c *gin.Context) {
		ctx := commonlogger.WithLogger(c.Request.Context(), requestLogger)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
