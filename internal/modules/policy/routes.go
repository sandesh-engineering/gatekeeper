package policy

import (
	"github.com/gin-gonic/gin"
)

func PermitRoutes(router gin.IRouter, policyHandler *PolicyHandler) {
	r := router.Group("/policy")

	r.GET("/:id", policyHandler.getPolicy)
	r.POST("/", policyHandler.createPolicy)
	r.PUT("/:id", policyHandler.updatePolicy)
	r.DELETE("/:id", policyHandler.deletePolicy)
}
