package queuer

import (
	"context"
	"testing"

	"server-api/internal/config"
	"server-api/internal/mqhelper"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/stretchr/testify/require"
)

// TestRedisPusherExample redis 生产者冒烟（miniredis 真链路——默认形态唯一
// 引擎；I-4：本测试必须在 queuer 包跑，engines.go 的 init 在此二进制链接，
// 生产注册表可达；mqhelper 包链接不到该注册）。
// 经 EngineProducer 走注册表而非 GetProducer 单例：TestQueuerShutdownReleasesProducer
// （server_test.go，文件序在前）已 ShutdownProducer 后 mqhelper 的 producerShutdown
// 闩锁在本测试进程内永久生效，GetProducer 在其后必报 "mq producer is shut down"
// （旧 resetProducerSingleton 只调 ShutdownProducer，实为闩锁而非复位——旧
// rabbit/kafka 冒烟因环境门控 skip 从未暴露）；EngineProducer 每次新构造、与
// 单例互不复用（形态同 commands_test.go 的 replay 全链路先例：Start 后 Produce）。
func TestRedisPusherExample(t *testing.T) {
	mr := miniredis.RunT(t)

	savedEngine := config.Current().Producer.Engine
	savedAddr := config.Current().Producer.Redis.Addr
	config.Current().Producer.Engine = "redis"
	config.Current().Producer.Redis.Addr = mr.Addr()
	t.Cleanup(func() {
		config.Current().Producer.Engine = savedEngine
		config.Current().Producer.Redis.Addr = savedAddr
	})

	p, err := mqhelper.EngineProducer("redis")
	require.NoError(t, err, "engines.go init 登记的 redis 生产工厂应可达")
	require.NoError(t, p.Start(context.Background()))
	t.Cleanup(func() { _ = p.Shutdown(context.Background()) })

	require.NoError(t, p.Produce(context.Background(), "smoke-redis-topic", []byte("smoke")))

	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	defer client.Close()
	n, err := client.LLen(context.Background(), "queue:smoke-redis-topic").Result()
	require.NoError(t, err)
	require.Equal(t, int64(1), n, "produce 应落 redis 队列（queue: 前缀，成环 produce 半边）")
}
