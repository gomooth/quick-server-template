package openapi

import (
	"server-api/modules/account/openapi/middleware"

	"github.com/gin-gonic/gin"
)

// Register 挂载开放面路由（含面专属中间件：限流 + 请求缓存，spec §9.6）。
func Register(router *gin.Engine) {
	// 面中间件在端口基础链之后、路由之前生效
	router.Use(middleware.IPRateLimit())
	router.Use(middleware.Cache())

	registerHealth(router)
	registerSystem(router)
}
