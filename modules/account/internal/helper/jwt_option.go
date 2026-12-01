package helper

import (
	"log/slog"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/memstore"
	"github.com/gin-contrib/sessions/redis"
	"github.com/gomooth/pkg/http/jwt"
	"github.com/gomooth/pkg/http/middleware"

	"server-api/internal/global"
	"server-api/modules/account/internal/attr"
)

// 会话窗口（滑动过期双窗口）——克隆者按安全策略需要在此调整后重启：
// SessionIdleTTL 空闲超时：受保护路由命中即顺延（无活动则到期登出）；
// SessionAbsoluteTTL 会话绝对上限：token 签发寿命（claims.exp），到期强制重登。
// guard 接线与登录签发两端配同值（见 guard.go / service<面段>/auth/service.go）。
const (
	SessionIdleTTL     = 2 * time.Hour
	SessionAbsoluteTTL = 7 * 24 * time.Hour
)

// JWTOption JWT 相关配置
func JWTOption(refresh bool) *jwt.Option {
	refreshDuration := time.Duration(0)
	if refresh {
		refreshDuration = 12 * time.Hour
	}

	return jwt.NewOption(
		[]byte(global.Config().App.Secret),
		attr.NewRole,
		jwt.WithRefreshDuration(refreshDuration),
	)
}

// SessionStore session 存储
func SessionStore(opt middleware.SessionOption) sessions.Store {
	if global.Config().Data.Redis.Enabled {
		return sessionRedisStore(opt)
	}

	return memstore.NewStore([]byte(global.Config().App.Secret))
}

func sessionRedisStore(opt middleware.SessionOption) sessions.Store {
	store, err := redis.NewStore(
		int(opt.MaxAge.Minutes()), // 有效时间，分钟
		"tcp",
		global.Config().Data.Redis.Addr,
		"", // username
		global.Config().Data.Redis.Password,
		[]byte(global.Config().App.Secret),
	)
	if nil != err {
		slog.Error("session redis store failed", "err", err)
	}

	return store
}
