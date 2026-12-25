package middleware

import (
	"context"
	"errors"
	"linked-clone/pkg/logger"
	"linked-clone/pkg/response"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// TimeoutMiddleware gives every request a context deadline. Handlers run on the
// request goroutine on purpose: a panic in a separate goroutine cannot be
// recovered by RecoveryMiddleware and would take the whole process down.
func TimeoutMiddleware(timeout time.Duration, logger logger.Logger) gin.HandlerFunc {
	return gin.HandlerFunc(func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()

		c.Request = c.Request.WithContext(ctx)
		c.Next()

		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return
		}

		logger.Warn("Request timeout", map[string]interface{}{
			"path":       c.Request.URL.Path,
			"method":     c.Request.Method,
			"timeout":    timeout.String(),
			"ip":         c.ClientIP(),
			"user_agent": c.Request.UserAgent(),
			"request_id": c.GetString("request_id"),
		})
		if !c.Writer.Written() {
			response.Error(c, http.StatusRequestTimeout, "Request timeout", "Request took too long to process")
			c.Abort()
		}
	})
}
