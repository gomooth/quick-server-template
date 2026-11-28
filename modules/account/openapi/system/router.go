package system

import (
	mw "server-api/modules/account/internal/middleware/openapi"

	"github.com/gin-gonic/gin"
)

// Register 开放面系统域路由分组（面壳 main.go NOTE 锚组合；
// spec 见 .ai-docs/superpowers/specs/2026-11-28-face-router-cohesion-design.md）。
func Register(router gin.IRouter) {
	api := new(Controller)

	// 需要完整认证的路由
	ra := router.Group("/systems",
		mw.SignDebug(), // 签名调试中间件（在 Auth 之前）
		mw.Auth(),
	)
	{
		ra.GET("/current-times", api.CurrentTime)
	}

	// 仅需 AppID 验证的路由（不需要签名校验）
	rs := router.Group("/systems",
		mw.SignDebug(), // 签名调试中间件
	)
	{
		rs.POST("/signatures", mw.AuthWithoutSign(), api.Sign)
	}
}
