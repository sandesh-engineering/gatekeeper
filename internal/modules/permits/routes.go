package permits

import (
	"github.com/gin-gonic/gin"
)

func PermitRoutes(router gin.IRouter, permitHandler *PermitHandler) {
	r := router.Group("/permits")

	/* Batch endpoints are left for now */
	r.GET("", permitHandler.getAllPermits)
	r.GET("/:id", permitHandler.getPermit)

	r.POST("/acquire", permitHandler.acquirePermit)
	r.POST("/:id/release", permitHandler.releasePermit)
	r.POST("/:id/renew", permitHandler.renewPermit)
}
