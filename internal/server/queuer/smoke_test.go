package queuer

import (
	"context"
	"testing"

	"server-api/internal/config"
	"server-api/internal/global"
	"server-api/internal/mqhelper"

	"github.com/stretchr/testify/require"
)

// TestRabbitPusherExample rabbit 生产者冒烟（需真实 broker；本地配置无 url 时
// skip 环境门控——I-4：本测试必须在 queuer 包跑（engines.go 的 init 在此二进制
// 链接，生产者注册表可达；mqhelper 包链接不到注册表）。
func TestRabbitPusherExample(t *testing.T) {
	if global.Config().Producer.RabbitMQ.URL == "" {
		t.Skip("rabbitmq url not configured, skip smoke")
	}

	savedEngine := config.Current().Producer.Engine
	config.Current().Producer.Engine = "rabbitmq"
	t.Cleanup(func() { config.Current().Producer.Engine = savedEngine })
	resetProducerSingleton(t)

	p, err := mqhelper.GetProducer()
	require.NoError(t, err)
	require.NoError(t, p.Produce(context.Background(), "test-rabbit", []byte("smoke")))
}

// TestKafkaPusherExample kafka 生产者冒烟（同上环境门控；engines.go 注册表可达）。
func TestKafkaPusherExample(t *testing.T) {
	if len(global.Config().Producer.Kafka.Addrs) == 0 {
		t.Skip("kafka addrs not configured, skip smoke")
	}

	savedEngine := config.Current().Producer.Engine
	config.Current().Producer.Engine = "kafka"
	t.Cleanup(func() { config.Current().Producer.Engine = savedEngine })
	resetProducerSingleton(t)

	p, err := mqhelper.GetProducer()
	require.NoError(t, err)
	for i := range 10 {
		require.NoError(t, p.Produce(context.Background(), "example-data", []byte{byte('a' + i)}))
	}
}

// resetProducerSingleton 经 Shutdown 复位单例（GetProducer/ShutdownProducer 语义）。
func resetProducerSingleton(t *testing.T) {
	t.Helper()
	_ = mqhelper.ShutdownProducer(context.Background())
}
