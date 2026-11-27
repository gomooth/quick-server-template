package middleware

import (
	"log/slog"
	"server-api/internal/global"
	"time"

	"github.com/gomooth/pkg/http/middleware"

	"github.com/gin-gonic/gin"
)

func Cache() gin.HandlerFunc {
	client, err := global.RedisClient()
	if err != nil {
		// Redis 未启用时 HTTP 缓存降级为直通（clone 开箱零外部依赖；spec §9.8 禁用组件返回 error 的容错）
		slog.Warn("openapi http cache disabled: redis unavailable", "err", err)
		return func(c *gin.Context) {}
	}

	return middleware.HttpCache(
		middleware.WithHttpCacheDebug(!global.Env().IsProd()),
		middleware.WithHttpCacheLogger(global.Log),
		middleware.WithHttpCacheGlobalDuration(15*time.Minute),
		middleware.WithHttpCacheGlobalHeaderKey("X-App-Id"),
		middleware.WithHttpCacheRedisStore(client),
		middleware.WithHttpCacheGlobalSkipFields("v"),
	)
}
