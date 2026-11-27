package middleware

import (
	"fmt"
	"log/slog"
	"server-api/internal/global"

	"github.com/gin-gonic/gin"

	"github.com/ulule/limiter/v3"
	"github.com/ulule/limiter/v3/drivers/store/redis"

	"github.com/gomooth/pkg/http/middleware"
)

const (
	ipLimit = "50-S" // 每个IP每秒50次
)

func IPRateLimit() gin.HandlerFunc {
	client, err := global.RedisClient()
	if err != nil {
		// Redis 未启用时限流降级为直通（clone 开箱零外部依赖；spec §9.8 禁用组件返回 error 的容错）
		slog.Warn("openapi rate limiter disabled: redis unavailable", "err", err)
		return func(c *gin.Context) {}
	}
	store, err := redis.NewStoreWithOptions(client, limiter.StoreOptions{
		Prefix: "openapi:limiter:byIp",
	})
	if err != nil {
		panic(fmt.Sprintf("openapi rate limiter store: %v", err))
	}

	rate, err := limiter.NewRateFromFormatted(ipLimit)
	if err != nil {
		panic(err)
	}

	limit := limiter.New(store, rate)

	return middleware.IPRateLimit(limit)
}
