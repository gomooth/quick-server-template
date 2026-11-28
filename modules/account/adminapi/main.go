package adminapi

import (
	"server-api/internal/config"
	"server-api/modules/account/adminapi/auth"
	"server-api/modules/account/adminapi/file"
	"server-api/modules/account/adminapi/user"
	"server-api/modules/account/internal/helper"
	accountmw "server-api/modules/account/internal/middleware"

	"github.com/gin-gonic/gin"
)

// Register 挂载管理端路由（面壳：端口级中间件 + 域 Register 组合）。
func Register(router *gin.Engine) {
	// 端口 HTTP 缓存（在端口基础中间件链之后、面路由之前生效）
	if cnf := config.Current().Server.Admin.Cache; cnf.Enabled {
		router.Use(accountmw.HTTPCache(cnf.Addr, cnf.Password, cnf.DB))
	}

	auth.Register(router) // 认证域：公开+受保护组域内自建

	// 受保护组：仅喂业务域（安全组合单点 helper.AdminGuard，spec §2 反目标）
	ra := router.Group("/admin", helper.AdminGuard()...)

	user.Register(ra)
	file.Register(ra)

	// NOTE: 域 Register 在此组合（import + 调用；受保护组的中间件组合留面壳）
}
