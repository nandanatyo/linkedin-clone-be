package routes

import "github.com/gin-gonic/gin"

func SetupRoutes(router *gin.Engine, deps *Dependencies) {
	v1 := router.Group("/api/v1")
	{

		AuthRoutes(v1, deps)

		UserRoutes(v1, deps)

		PostRoutes(v1, deps)

		JobRoutes(v1, deps)

	}
}
