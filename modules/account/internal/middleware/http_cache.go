package middleware

import (
	"server-api/internal/global"
	"server-api/modules/account/internal/helper"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gomooth/pkg/http/jwt"
	"github.com/gomooth/pkg/http/middleware"
	"github.com/redis/go-redis/v9"
)

// HTTPCache 按端口构造 HTTP 缓存中间件（缓存 Redis 连接参数由端口运行器传入）。
func HTTPCache(addr, password string, db int) gin.HandlerFunc {
	jwtOpt := helper.JWTOption(false)
	return middleware.HttpCache(
		middleware.WithHttpCacheLogger(global.Log),
		middleware.WithHttpCacheUserIDFunc(func(c *gin.Context) (uint, error) {
			user, err := jwt.ParseJWTUser(c, jwtOpt)
			if err != nil || user == nil {
				return 0, err
			}
			return user.ID, nil
		}),
		middleware.WithHttpCacheGlobalDuration(5*time.Minute),
		middleware.WithHttpCacheRedisStore(redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
			DB:       db,
		})),
		middleware.WithHttpCacheGlobalSkipFields("v"),
		middleware.WithHttpCacheRouteSkipFiledPolicy("/user/", false),
	)
}
