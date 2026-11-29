// Package adminport 管理端端口运行器（:8001，面向管理后台，JWT 鉴权独立、
// 会话键空间与用户端隔离）。生命周期壳由 httpserver.Runner 承载。
package adminport

import (
	"context"

	"server-api/internal/audit"
	"server-api/internal/config"
	"server-api/internal/httpserver"
	"server-api/internal/registry"

	"github.com/gin-gonic/gin"
	"github.com/gomooth/framework/app"
	"github.com/gomooth/xerror"
)

type server struct {
	runner *httpserver.Runner
}

// New 构造管理端端口运行器。
func New(_ context.Context) app.IApp {
	cnf := config.Current().Server.Admin
	return &server{
		runner: httpserver.NewRunner(
			"admin-port",
			registry.PortAdmin,
			cnf.Addr,
			cnf.Host,
			// 审计恒挂（production-ready item 8）：Mount 的 Use 必须先于 Runner 的
			// registry.Routes 挂载循环——gin Use 只对后续注册的路由生效，顺序即覆盖面
			func(r *gin.Engine) {
				httpserver.Setup(r, "admin")
				audit.Mount(r)
				// 面级件（HTTP 缓存）经 registry 注册、端口装配取挂
				httpserver.MountPortMiddlewares(r, registry.PortAdmin)
			},
		),
	}
}

func (s *server) Start(_ context.Context) error {
	return s.runner.Start()
}

func (s *server) Shutdown(_ context.Context) error {
	if err := s.runner.Shutdown(); err != nil {
		return xerror.Wrap(err, "admin port server shutdown failed")
	}
	return nil
}
