package mqhelper

import (
	"context"
	"errors"
	"sync"

	"server-api/internal/global"

	"github.com/gomooth/pkg/mq"
	"github.com/gomooth/pkg/mq/kafka"
)

// producer 为平台消息设施：懒构造于首次 GetProducer；
// 由 queuer 运行器的 Shutdown 统一收口释放（不注册 global.RegisterRelease）。
var (
	mu       sync.Mutex
	producer mq.IProducer
	shutdown bool
)

// ErrProducerNotConfigured 未配置 Producer.Kafka.Addrs 的哨兵错误——
// 冒烟测试经 errors.Is 判定走环境门控（skip 而非 fail）。
var ErrProducerNotConfigured = errors.New("kafka producer addrs not configured")

// GetProducer 返回 Kafka 生产者单例（懒构造，不建连）。
// 未配置 Producer.Kafka.Addrs 返回 ErrProducerNotConfigured；
// 已关闭后再调用返回独立的 shut down 错误（两类可区分）。
func GetProducer() (mq.IProducer, error) {
	mu.Lock()
	defer mu.Unlock()

	if shutdown {
		return nil, errors.New("kafka producer is shut down")
	}
	if producer != nil {
		return producer, nil
	}
	if len(global.Config().Producer.Kafka.Addrs) == 0 {
		return nil, ErrProducerNotConfigured
	}

	producer = kafka.NewProducer(global.Config().Producer.Kafka.Addrs)
	return producer, nil
}

// ShutdownProducer 关闭生产者（幂等；应在 app 关闭时调用）。
func ShutdownProducer(ctx context.Context) error {
	mu.Lock()
	defer mu.Unlock()

	if shutdown {
		return nil
	}
	shutdown = true
	if producer == nil {
		return nil
	}
	return producer.Shutdown(ctx)
}
