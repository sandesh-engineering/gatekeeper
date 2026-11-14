package server

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/sandesh-engineering/gatekeeper.git/internal/middleware"
	"github.com/sandesh-engineering/gatekeeper.git/internal/modules/health"
)

func NewAppRouter(log *slog.Logger, env string) *gin.Engine {
	if env == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	/* No gin.Default since it automatically registers Gin's logger and recovery middleware */
	router := gin.New()

	/* Middlewares */
	router.Use(
		middleware.RequestId(),
		middleware.AccessLogger(log),
		middleware.Recovery(log),
	)

	/* App routes */

	// v1 := router.Group("/api/v1")

	/* Health routes (Liveliness and Readiness) */
	health.HealthRoutes(router)

	return router
}
