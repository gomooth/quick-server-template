package openapi

import (
	"server-api/internal/global"
	mw "server-api/modules/account/internal/middleware/openapi"
	"server-api/modules/account/openapi/system"
	health "server-api/shared/health/api"

	"github.com/gin-gonic/gin"

	"github.com/gomooth/pkg/http/middleware"
)

// Register 挂载开放面路由（面壳：面级中间件 + 健康探针 + 域 Register 组合）。
func Register(router *gin.Engine) {
	// 面中间件在端口基础链之后、路由之前生效
	router.Use(mw.IPRateLimit())
	router.Use(mw.Cache())

	// 面壳探针路由（原 health.go 内联；/healthz /readyz 供 K8s/负载均衡就绪探测）
	ctrl := new(health.Controller)
	router.GET("/ping", ctrl.Ping)
	router.GET("/healthz", ctrl.Liveness)
	router.GET("/readyz", ctrl.Readiness)
	router.Any("/endpoint", middleware.HttpPrinter(global.Log), ctrl.Endpoint)

	system.Register(router)

	// NOTE: 域 Register 在此组合（import + 调用；受保护组的中间件组合留面壳）
}
