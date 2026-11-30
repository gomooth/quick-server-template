package helper

import (
	"server-api/internal/global"
	"server-api/modules/account/internal/attr"
	sharedaudit "server-api/shared/audit"

	"github.com/gin-gonic/gin"

	"github.com/gomooth/pkg/http/jwt"
	"github.com/gomooth/pkg/http/middleware"
)

// AdminGuard 管理端口受保护组中间件链（面壳组与 auth 域受保护组共用同一组合，前缀经 facepath）；
// 改端口安全策略只动这里——spec 见 .ai-docs/superpowers/specs/2026-11-28-followup-guards-service-nesting-design.md）。
// 链尾 identity setter 为审计中间件写入操作者身份（sharedaudit.IdentityKey——模块→模块
// 的解耦键，平台侧不 import 模块；production-ready item 8）。
func AdminGuard() []gin.HandlerFunc {
	return []gin.HandlerFunc{
		middleware.RESTFul(global.ApiVersionLatest),
		middleware.JWTStatefulWith(
			[]byte(global.Config().App.Secret),
			attr.NewRole,
			AdminStatefulStore(), // 多地登录
		),
		middleware.WithRole(attr.RoleSuper),
		auditIdentitySetter(),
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
		auditIdentitySetter(),
	}
}

// auditIdentitySetter guard 链尾身份注入：复析 JWT（调用形态对照
// internal/middleware/http_cache.go 的 ParseJWTUser）成功 → 写 sharedaudit.IdentityKey；
// 失败不写（JWT 中间件已 abort 401，setter 不会执行；防御性兜底不 set）。
// 审计中间件在后置采集阶段读取该键取操作者身份。Role 取最强角色（genre
// 最大）：管理员常持 roles=[user,super]，取首个会把管理操作记成 user。
func auditIdentitySetter() gin.HandlerFunc {
	jwtOpt := JWTOption(false)
	return func(c *gin.Context) {
		user, err := jwt.ParseJWTUser(c, jwtOpt)
		if err != nil || user == nil {
			return
		}
		role := ""
		var strongest uint8
		for _, r := range user.RolesRef() {
			if g := attr.Role2Genre(r); g >= strongest {
				strongest = g
				role = r.String()
			}
		}
		c.Set(sharedaudit.IdentityKey, sharedaudit.Identity{
			UserID:  user.ID,
			Account: user.Account,
			Role:    role,
		})
	}
}
