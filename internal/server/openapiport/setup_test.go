package openapiport

import (
	"reflect"
	"runtime"
	"testing"

	"server-api/testhelper"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func funcName(h gin.HandlerFunc) string {
	return runtime.FuncForPC(reflect.ValueOf(h).Pointer()).Name()
}

// TestOpenAPIMiddlewareChainShape 开放面自定义链形状防回归锁：机器面与
// httpserver.Setup 分叉属端口安全边界——无 CORS/XSS（机器面无浏览器
// 流量），有 TraceContext/Metrics（链路断点与打点不缺位）。新协议级
// 中间件入链属架构决策，应连带更新本断言与 setupEngine 链注释。
func TestOpenAPIMiddlewareChainShape(t *testing.T) {
	require.NoError(t, testhelper.SetupTest(), "测试配置装载失败")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	setupEngine(r)

	// 测试配置 http_log=true：Recovery + TraceContext + Metrics +
	// HttpContext + HttpLogger（无 CORS/XSS——机器面）
	names := make([]string, 0, len(r.Handlers))
	for _, h := range r.Handlers {
		names = append(names, funcName(h))
	}
	require.Len(t, r.Handlers, 5, "开放面链形状: %v", names)
	assert.Contains(t, names[0], "Recovery", "第 1 环：Recovery")
	assert.Contains(t, names[1], "TraceContext", "第 2 环：TraceContext（W3C traceparent 提取/回写）")
	assert.Contains(t, names[2], "Metrics", "第 3 环：Metrics（请求计数/延迟直方图，恒挂链）")
	assert.Contains(t, names[3], "HttpContext", "第 4 环：HttpContext（gomooth 共享件，建 server span）")
	assert.Contains(t, names[4], "HttpLogger", "第 5 环：HttpLogger（http_log=true）")

	// 机器面分叉点：无 CORS/XSS
	for _, n := range names {
		assert.NotContains(t, n, "cors", "机器面无 CORS: %s", n)
		assert.NotContains(t, n, "xss", "机器面无 XSSFilter: %s", n)
	}
}
