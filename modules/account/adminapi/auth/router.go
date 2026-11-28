package auth

import (
	"server-api/internal/global"
	"server-api/modules/account/internal/attr"
	"server-api/modules/account/internal/helper"

	"github.com/gin-gonic/gin"

	"github.com/gomooth/pkg/http/middleware"
)

// Register 管理端认证域路由分组（面壳 main.go NOTE 锚组合；认证域例外：
// 公开+受保护两组域内自建，spec 见 .ai-docs/superpowers/specs/2026-11-28-face-router-cohesion-design.md）。
func Register(router gin.IRouter) {
	api := Controller{}

	// 公开：登录
	ra := router.Group(
		"/admin/auth",
		middleware.RESTFul(global.ApiVersionLatest),
	)
	{
		ra.POST("/tokens", api.Token)
	}

	// 认证：登出 + 改密
	ra2 := router.Group(
		"/admin/auth",
		middleware.RESTFul(global.ApiVersionLatest),
		middleware.JWTStatefulWith(
			[]byte(global.Config().App.Secret),
			attr.NewRole,
			helper.AdminStatefulStore(),
		),
		middleware.WithRole(attr.RoleSuper),
	)
	{
		ra2.DELETE("/tokens", api.Logout)
		ra2.PUT("/passwords", api.ChangePwd)
	}
}
