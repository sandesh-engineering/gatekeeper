package health

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func HealthRoutes(router gin.IRouter) {
	r := router.Group("/health")

	r.GET("/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "alive",
		})
	})

	r.GET("/ready", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ready",
		})
	})
}
