package userapi

import (
	"server-api/internal/config"
	"server-api/modules/account/internal/middleware"

	"github.com/gin-gonic/gin"
)

// Register 挂载用户端路由（含该端口的 HTTP 缓存，spec §9.6）。
func Register(router *gin.Engine) {
	// 端口 HTTP 缓存（在端口基础中间件链之后、面路由之前生效）
	if cnf := config.Current().Server.User.Cache; cnf.Enabled {
		router.Use(middleware.HTTPCache(cnf.Addr, cnf.Password, cnf.DB))
	}

	// 公开路由：user 登录
	registerAuth(router)

	// 受保护路由（JWT + RoleUser）
	// 未来 user 模块在此注册
	// g := router.Group("/user",
	//     middleware.JWTStatefulWith(...),
	//     middleware.WithRole(attr.RoleUser),
	// )
	// registerXxx(g)
}
