// Package httpserver 提供端口运行器共用能力：基础中间件链、运行期错误上报。
// 端口（user/admin/openapi）运行器据此组装各自的 gin 引擎。
package httpserver

import (
	"fmt"
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/gomooth/framework/app"
	"github.com/gomooth/pkg/http/middleware"

	"server-api/internal/global"
)

// Setup 组装端口基础中间件链（顺序不要随意调整）：
// Recovery → SecurityHeaders → CORS(port) → XSSFilter → TraceContext → Metrics →
// BodyLimit → HttpContext → [HttpLogger]。
// port ∈ "user"/"admin"（"openapi" 机器面不走 Setup：无 CORS/XSS，自备链）。
// Recovery 为本包自研件（panic 落文件日志+trace_id，替代 gin.Recovery 的
// 纯 stderr 形态，见 recovery.go）。
// SecurityHeaders 紧随 Recovery、在 CORS 之外层：CORS 应答预检请求时中止
// 后续处理，安全头须在那之前设好（见 security_headers.go）。
// BodyLimit 排在 TraceContext 与 Metrics 之后：被拒的 413 同样计指标、带
// 链路上下文，与开放面链一致（三端口对被拒请求的可观测性相同）；排在
// HttpContext 之前：超限请求不建 server span，也不到达一切读请求体的下游件
// （端口面级件如审计快照、处理器）。
// 端口 HTTP 缓存不在此挂：实现归模块（account/internal/middleware），
// 由面挂载点按 [server.<port>].cache.enabled 门控自挂（路由组级选择）。
func Setup(r *gin.Engine, port string) {
	r.Use(Recovery())
	r.Use(SecurityHeaders())
	r.Use(CORS(port))

	r.Use(XSSFilter())
	r.Use(TraceContext())
	r.Use(Metrics(port))
	r.Use(BodyLimit())
	r.Use(middleware.HttpContext())

	// 开启 http 日志
	if global.Config().App.Log.HttpLog && global.Log != nil {
		r.Use(middleware.HttpLogger(middleware.HttpLoggerOption{
			Logger:    global.Log,
			OnlyError: global.Config().App.Log.HttpLogOnlyError,
		}))
	}

	// 非调试模式下，启用发布模式
	if global.Env().IsProd() && global.Config().App.Log.Level != "debug" {
		gin.SetMode(gin.ReleaseMode)
	}
}

// ReportStartError 上报端口运行期致命错误：经 app.ReportFailure 触发 manager
// 优雅关闭链路（逆序 Shutdown + global.Release），Run 返回该错误、进程非零
// 退出——替代直接 log.Fatalf 杀进程（资源仍要释放）与旧自发 SIGTERM 形态
// （退出码丢失、信号 handler 注册时序竞态）。
func ReportStartError(name string, err error) {
	slog.Error("port server runtime error, trigger graceful shutdown", "name", name, "err", err)
	app.ReportFailure(fmt.Errorf("port %s runtime error: %w", name, err))
}
