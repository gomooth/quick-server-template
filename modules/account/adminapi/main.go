package adminapi

import (
	"server-api/internal/config"
	"server-api/internal/global"
	"server-api/modules/account/internal/attr"
	"server-api/modules/account/internal/helper"
	accountmw "server-api/modules/account/internal/middleware"

	"github.com/gin-gonic/gin"

	"github.com/gomooth/pkg/http/middleware"
)

// Register 挂载管理端路由（含该端口的 HTTP 缓存，spec §9.6）。
func Register(router *gin.Engine) {
	// 端口 HTTP 缓存（在端口基础中间件链之后、面路由之前生效）
	if cnf := config.Current().Server.Admin.Cache; cnf.Enabled {
		router.Use(accountmw.HTTPCache(cnf.Addr, cnf.Password, cnf.DB))
	}

	// 公开路由：admin 登录
	registerAuth(router)

	// 受保护路由：JWT + RoleSuper
	ra := router.Group(
		"/admin",
		middleware.RESTFul(global.ApiVersionLatest),
		middleware.JWTStatefulWith(
			[]byte(global.Config().App.Secret),
			attr.NewRole,
			helper.AdminStatefulStore(), // 多地登录
		),
		middleware.WithRole(attr.RoleSuper),
	)

	registerUser(ra)
	registerFile(ra)
}
