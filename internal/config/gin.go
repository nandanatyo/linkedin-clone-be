package config

import (
	"linked-clone/internal/middleware"
	"linked-clone/pkg/logger"
	"time"

	"github.com/gin-gonic/gin"
)

func NewGinEngine(cfg *Config, logger logger.StructuredLogger) *gin.Engine {

	if cfg.Server.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else if cfg.Server.Environment == "test" {
		gin.SetMode(gin.TestMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	r := gin.New()

	// Rate limits are keyed by client IP, so X-Forwarded-For only counts when it
	// comes from a proxy that the operator listed.
	if err := r.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
		logger.Fatal("Invalid TRUSTED_PROXIES", "error", err)
	}

	r.Use(middleware.RecoveryMiddleware(logger))

	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.CorrelationMiddleware())

	r.Use(middleware.TracingMiddleware("linkedin-clone", logger))

	r.Use(middleware.EnhancedSecurityHeaders())
	r.Use(middleware.SQLInjectionProtection(logger))
	r.Use(middleware.XSSProtection(logger))
	r.Use(middleware.InputValidation(logger))
	r.Use(middleware.SecurityMonitoring(logger))

	r.Use(middleware.CORSMiddleware())

	r.Use(middleware.LoggerMiddleware(logger))

	if cfg.Server.Environment == "production" {
		r.Use(middleware.RateLimitMiddleware(time.Second, 100, logger))
	} else {
		r.Use(middleware.RateLimitMiddleware(time.Second, 1000, logger))
	}

	r.Use(middleware.PerformanceMiddleware(logger))

	r.Use(middleware.TimeoutMiddleware(30*time.Second, logger))

	fileUploadConfig := middleware.FileUploadMiddleware(
		10<<20,
		[]string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".pdf", ".doc", ".docx"},
	)

	r.Use(func(c *gin.Context) {
		c.Set("fileUploadMiddleware", fileUploadConfig)
		c.Next()
	})

	return r
}

func ApplyFileUploadMiddleware(c *gin.Context) {
	if middleware, exists := c.Get("fileUploadMiddleware"); exists {
		if mw, ok := middleware.(gin.HandlerFunc); ok {
			mw(c)
		}
	}
}

func FileUploadMiddlewareWithCustomLimits(maxSize int64, allowedTypes []string) gin.HandlerFunc {
	return middleware.FileUploadMiddleware(maxSize, allowedTypes)
}
