package helper

import (
	"server-api/internal/global"
	"server-api/modules/account/internal/attr"

	"github.com/gin-gonic/gin"

	"github.com/gomooth/pkg/http/middleware"
)

// AdminGuard 管理端口受保护组中间件链（面壳 /admin 组与 auth 域受保护组共用同一组合；
// 改端口安全策略只动这里——spec 见 .ai-docs/superpowers/specs/2026-11-28-followup-guards-service-nesting-design.md）。
func AdminGuard() []gin.HandlerFunc {
	return []gin.HandlerFunc{
		middleware.RESTFul(global.ApiVersionLatest),
		middleware.JWTStatefulWith(
			[]byte(global.Config().App.Secret),
			attr.NewRole,
			AdminStatefulStore(), // 多地登录
		),
		middleware.WithRole(attr.RoleSuper),
	}
}

// UserGuard 用户端口受保护组中间件链（链同构：单端登录 + RoleUser；
// auth 域受保护组与未来用户端业务域共用）。
func UserGuard() []gin.HandlerFunc {
	return []gin.HandlerFunc{
		middleware.RESTFul(global.ApiVersionLatest),
		middleware.JWTStatefulWith(
			[]byte(global.Config().App.Secret),
			attr.NewRole,
			UserStatefulStore(), // 单端登录
		),
		middleware.WithRole(attr.RoleUser),
	}
}
