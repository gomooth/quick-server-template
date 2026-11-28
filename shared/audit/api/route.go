package api

import (
	"github.com/gin-gonic/gin"
)

// Register 挂载审计日志查询路由（相对路径 /audits，由挂载组带 /admin 前缀；
// 受保护组经 account 代挂传入，本包不自建安全组合——形态对照 shared/health/api）。
func Register(router gin.IRouter) {
	ctrl := new(Controller)

	router.GET("/audits", ctrl.List)
}
