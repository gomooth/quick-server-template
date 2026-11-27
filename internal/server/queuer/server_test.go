package queuer

import (
	"context"
	"testing"

	"server-api/internal/config"
	"server-api/internal/mqhelper"
	"server-api/internal/registry"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuildServerUnsupportedEngine 验证非法引擎名启动报错（不静默空转，spec §13-7）。
func TestBuildServerUnsupportedEngine(t *testing.T) {
	_, err := buildServer("grpc")
	assert.Error(t, err, "非法引擎应返回 error")
}

// TestFilterConsumersByEngine 验证按引擎过滤：只启动匹配引擎的消费者项。
func TestFilterConsumersByEngine(t *testing.T) {
	registry.RegisterConsumer(registry.Consumer{Engine: "redis", Topic: "q-redis"})
	registry.RegisterConsumer(registry.Consumer{Engine: "kafka", Topic: "q-kafka"})
	registry.RegisterConsumer(registry.Consumer{Engine: "httpsqs", Topic: "q-httpsqs"})

	got := filterConsumers("redis")
	require.Len(t, got, 1)
	assert.Equal(t, "q-redis", got[0].Topic)

	got = filterConsumers("kafka")
	require.Len(t, got, 1)
	assert.Equal(t, "q-kafka", got[0].Topic)

	assert.Empty(t, filterConsumers("httpsqs-x-none"))
}

// TestNormalizeEngine 验证引擎名归一：空值默认 redis，大小写不敏感。
func TestNormalizeEngine(t *testing.T) {
	assert.Equal(t, "redis", normalizeEngine(""))
	assert.Equal(t, "redis", normalizeEngine("Redis"))
	assert.Equal(t, "kafka", normalizeEngine(" KAFKA "))
}

// TestStartRejectsUnknownEngine 验证 Start 集成路径上非法引擎值报错而非静默跳过
// （终审 Important #4：filter 先行导致 buildServer 的报错分支不可达）。
func TestStartRejectsUnknownEngine(t *testing.T) {
	saved := config.Current().Consumer.Engine
	config.Current().Consumer.Engine = "reids"
	t.Cleanup(func() { config.Current().Consumer.Engine = saved })

	svr := New(context.Background())
	err := svr.Start(context.Background())
	assert.Error(t, err, "非法引擎值应启动报错（不静默空转）")
}

// TestQueuerShutdownReleasesProducer 验证 queuer 关闭时释放 producer
// （终审 deferred：producer 注释声称的释放接线此前未接——旧 consumer app 行为回归）。
func TestQueuerShutdownReleasesProducer(t *testing.T) {
	saved := config.Current().Producer.Kafka.Addrs
	config.Current().Producer.Kafka.Addrs = []string{"127.0.0.1:1"}
	t.Cleanup(func() { config.Current().Producer.Kafka.Addrs = saved })

	// 懒构造 producer（假地址，不真连）
	_, err := mqhelper.GetProducer()
	require.NoError(t, err)

	svr := New(context.Background())
	require.NoError(t, svr.Start(context.Background())) // 无匹配消费者 → skip 路径
	require.NoError(t, svr.Shutdown(context.Background()))

	_, err = mqhelper.GetProducer()
	assert.Error(t, err, "queuer 关闭应已释放 producer（禁止复用已关闭实例）")
}
