package httpserver

import (
	"bytes"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"server-api/internal/global"
)

// defaultMaxBodyBytes 请求体上限缺省值 10MiB：[server].max_body_bytes 未配置
// 或 <=0 时取此值。
const defaultMaxBodyBytes int64 = 10 << 20

// BodyLimit 请求体上限中间件（协议级，三端口共用）。没有它端口对请求体
// 不设上限：下游读请求体的内存开销随请求体线性增长（如开放面验签整份读入
// 内存），超大请求即可打满内存。上限取 [server].max_body_bytes，每次请求
// 读取，热重载即时生效。
//
// 判定两步，被拒请求不调用 Next、下游件一律不执行：
//   - Content-Length 已知且超限：直接拒绝，不读请求体；
//   - 长度未知（chunked）或声明不可信：最多读到上限加 1 字节，读满即拒绝。
//
// 放行的请求整份读入内存后回填，ContentLength 置为实际长度——下游按已知
// 长度处理，读到的字节数已有上界，无需各自设防；代价是每个带体请求最多
// 占上限大小的内存。
//
// 拒绝应答只带状态码、不带响应体（协议级应答，与 CORS 预检同级）：超限
// 413，读取出错 400（多为连接中途断开，响应未必送达）。
func BodyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := global.Config().Server.MaxBodyBytes
		if limit <= 0 {
			limit = defaultMaxBodyBytes
		}

		// 无请求体直接放行。Body 可能为 nil（程序内构造的请求），读取会 panic；
		// 真实服务端请求无体时为 http.NoBody
		body := c.Request.Body
		if body == nil || body == http.NoBody {
			c.Next()
			return
		}

		if c.Request.ContentLength > limit {
			c.AbortWithStatus(http.StatusRequestEntityTooLarge)
			return
		}

		data, err := io.ReadAll(io.LimitReader(body, limit+1))
		if err != nil {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		if int64(len(data)) > limit {
			c.AbortWithStatus(http.StatusRequestEntityTooLarge)
			return
		}

		c.Request.Body = io.NopCloser(bytes.NewReader(data))
		c.Request.ContentLength = int64(len(data))
		c.Next()
	}
}
