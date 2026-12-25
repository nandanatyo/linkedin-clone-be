package server

import (
	"context"
	"linked-clone/internal/background"
	"linked-clone/internal/config"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const readinessTimeout = 2 * time.Second

type readinessCheck func(ctx context.Context) error

func registerOperationalRoutes(r *gin.Engine, cfg *config.Config, checks map[string]readinessCheck, cleanup *background.SessionCleanupService) {
	startedAt := time.Now()

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"service":     "LinkedIn Clone API",
			"version":     "1.0.0",
			"environment": cfg.Server.Environment,
			"endpoints": gin.H{
				"health":     "/health",
				"ready":      "/ready",
				"background": "/background",
				"api":        "/api/v1",
			},
		})
	})

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":      "OK",
			"service":     "LinkedIn Clone API",
			"version":     "1.0.0",
			"environment": cfg.Server.Environment,
			"timestamp":   time.Now().UTC().Format(time.RFC3339),
			"uptime":      time.Since(startedAt).Round(time.Second).String(),
		})
	})

	r.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
		defer cancel()

		status, code := "ready", http.StatusOK
		results := gin.H{}
		for name, check := range checks {
			if err := check(ctx); err != nil {
				results[name] = "unavailable"
				status, code = "not_ready", http.StatusServiceUnavailable
				continue
			}
			results[name] = "ok"
		}

		c.JSON(code, gin.H{
			"status":    status,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
			"checks":    results,
		})
	})

	r.GET("/background", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"background_tasks": gin.H{"session_cleanup": cleanup.GetMetrics()},
			"timestamp":        time.Now().UTC().Format(time.RFC3339),
		})
	})
}
