package adminapi

import (
	"server-api/modules/account/adminapi/user"

	"github.com/gin-gonic/gin"
)

func registerUser(router gin.IRouter) {
	api := user.Controller{}
	ra := router.Group("/users")
	{
		ra.GET("", api.Paginate)
		ra.POST("", api.Create)
		ra.PUT("/:id", api.Modify)
	}
}
