package openapiport

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"server-api/internal/registry"
	"server-api/testhelper"
)

func funcName(h gin.HandlerFunc) string {
	return runtime.FuncForPC(reflect.ValueOf(h).Pointer()).Name()
}

// TestOpenAPIMiddlewareChainShape 开放面自定义链形状防回归锁：机器面与
// httpserver.Setup 分叉属端口安全边界——无 CORS/XSS（机器面无浏览器
// 流量），有 TraceContext/Metrics/BodyLimit（链路断点、打点与请求体上限
// 不缺位）。新协议级中间件入链属架构决策，应连带更新本断言与 setupEngine
// 链注释。
// 面级件（IPRateLimit/httpCache）随端口装配（原住
// account 面壳，归位后在一切面路由注册前挂载，克隆者单文件看全端口栈）。
func TestOpenAPIMiddlewareChainShape(t *testing.T) {
	require.NoError(t, testhelper.SetupTest(), "测试配置装载失败")

	// MountPortMiddlewares 空注册=装配异常（启动期 panic 语义）——形状测试
	// 自挂 no-op 工厂满足前置（返回 nil 即零件挂载，链形状不受污染）；
	// 注册态清理防同包泄漏（消费测试的真实工厂）
	registry.RegisterPortMiddleware(registry.PortOpenAPI, registry.OrderFeature,
		func() []gin.HandlerFunc { return nil })
	t.Cleanup(registry.ResetForTest)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	setupEngine(r)

	// 测试配置 http_log=true：Recovery + SecurityHeaders + TraceContext +
	// Metrics + BodyLimit + HttpContext + HttpLogger + IPRateLimit + httpCache
	// （无 CORS/XSS——机器面）
	names := make([]string, 0, len(r.Handlers))
	for _, h := range r.Handlers {
		names = append(names, funcName(h))
	}
	require.Len(t, r.Handlers, 9, "开放面链形状: %v", names)
	assert.Contains(t, names[0], "Recovery", "第 1 环：Recovery")
	assert.Contains(t, names[1], "SecurityHeaders", "第 2 环：SecurityHeaders（安全响应头，三端口一致）")
	assert.Contains(t, names[2], "TraceContext", "第 3 环：TraceContext（W3C traceparent 提取/回写）")
	assert.Contains(t, names[3], "Metrics", "第 4 环：Metrics（请求计数/延迟直方图，恒挂链）")
	assert.Contains(t, names[4], "BodyLimit", "第 5 环：BodyLimit（请求体上限，先于验签等读请求体的面级件）")
	assert.Contains(t, names[5], "HttpContext", "第 6 环：HttpContext（gomooth 共享件，建 server span）")
	assert.Contains(t, names[6], "HttpLogger", "第 7 环：HttpLogger（http_log=true）")
	// 面级件两环：函数名随装配环境大小写不同——Redis 未启用走本地降级直通件
	// （ipRateLimit/httpCache），启用环境返回 pkg 件（IPRateLimit/HttpCache）——
	// 双候选断言消环境耦合
	assert.True(t, strings.Contains(names[7], "ipRateLimit") || strings.Contains(names[7], "IPRateLimit"),
		"第 8 环：面级 IP 限流（大小写随 Redis 启用态）: %s", names[7])
	assert.True(t, strings.Contains(names[8], "httpCache") || strings.Contains(names[8], "HttpCache"),
		"第 9 环：面级 HTTP 缓存（大小写随 Redis 启用态）: %s", names[8])

	// 机器面分叉点：无 CORS/XSS
	for _, n := range names {
		assert.NotContains(t, n, "cors", "机器面无 CORS: %s", n)
		assert.NotContains(t, n, "xss", "机器面无 XSSFilter: %s", n)
	}
}

// TestOpenAPIFaceMiddlewareConsumed registry 面级件消费验证：注册的工厂
// 件随端口 setupEngine 挂载且先于路由生效（带模块依赖面级件的挂载通道，
// 消费先例 userport/adminport）。
func TestOpenAPIFaceMiddlewareConsumed(t *testing.T) {
	require.NoError(t, testhelper.SetupTest(), "测试配置装载失败")
	t.Cleanup(registry.ResetForTest)

	var hit int32
	registry.RegisterPortMiddleware(registry.PortOpenAPI, registry.OrderFeature,
		func() []gin.HandlerFunc {
			return []gin.HandlerFunc{func(c *gin.Context) {
				atomic.AddInt32(&hit, 1)
				c.Next()
			}}
		})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	setupEngine(r)
	r.GET("/probe", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/probe", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, int32(1), atomic.LoadInt32(&hit), "registry 注册的面级件应被端口装配消费")
}
