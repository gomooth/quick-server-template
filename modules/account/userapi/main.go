package userapi

import (
	"server-api/internal/config"
	"server-api/modules/account/internal/middleware"
	"server-api/modules/account/userapi/auth"

	"github.com/gin-gonic/gin"
)

// Register 挂载用户端路由（面壳：端口级中间件 + 域 Register 组合）。
func Register(router *gin.Engine) {
	// 端口 HTTP 缓存（在端口基础中间件链之后、面路由之前生效）
	if cnf := config.Current().Server.User.Cache; cnf.Enabled {
		router.Use(middleware.HTTPCache(cnf.Addr, cnf.Password, cnf.DB))
	}

	auth.Register(router)

	// NOTE: 域 Register 在此组合（import + 调用；受保护组的中间件组合留面壳）
}
