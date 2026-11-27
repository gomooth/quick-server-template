// Package openapiport 三方开放面运行器（:8002，AppID + 签名鉴权）。
// 生命周期壳由 httpserver.Runner 承载；面专属中间件（限流/请求缓存）随面挂载。
package openapiport

import (
	"context"

	"server-api/internal/config"
	"server-api/internal/global"
	"server-api/internal/httpserver"
	"server-api/internal/registry"

	"github.com/gin-gonic/gin"

	"github.com/gomooth/pkg/framework/app"
	"github.com/gomooth/pkg/http/middleware"
	"github.com/gomooth/xerror"
)

type server struct {
	runner *httpserver.Runner
}

// New 构造开放面运行器（中间件链与用户/管理端口不同：无 CORS/XSS，机器面）。
func New(_ context.Context) app.IApp {
	cnf := config.Current().Server.OpenAPI
	return &server{
		runner: httpserver.NewRunner(
			"openapi-port",
			registry.PortOpenAPI,
			cnf.Addr,
			cnf.Host,
			func(r *gin.Engine) {
				r.Use(gin.Recovery())
				r.Use(middleware.HttpContext())

				// 开启 http 日志
				if config.Current().App.Log.HttpLog && global.Log != nil {
					r.Use(middleware.HttpLogger(middleware.HttpLoggerOption{
						Logger:    global.Log,
						OnlyError: config.Current().App.Log.HttpLogOnlyError,
					}))
				}

				// 非调试模式下，启用发布模式（判定与 httpserver.Setup 统一）
				if global.Env().IsProd() && config.Current().App.Log.Level != "debug" {
					gin.SetMode(gin.ReleaseMode)
				}
			},
		),
	}
}

func (s *server) Start(_ context.Context) error {
	return s.runner.Start()
}

func (s *server) Shutdown(_ context.Context) error {
	if err := s.runner.Shutdown(); err != nil {
		return xerror.Wrap(err, "openapi port server shutdown failed")
	}
	return nil
}
