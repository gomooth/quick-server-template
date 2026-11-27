package mqhelper

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"server-api/modules/example/consumer"
)

// TestKafkaPusherExample Kafka 生产者冒烟（需真实 Kafka；本地配置无 addrs 时
// 返回哨兵 ErrProducerNotConfigured——环境门控 skip 而非 fail；其余错误
// （构造失败/已关闭）维持 Fatal）。
func TestKafkaPusherExample(t *testing.T) {
	ctx := context.Background()
	pusher, err := GetProducer()
	if err != nil {
		if errors.Is(err, ErrProducerNotConfigured) {
			t.Skipf("kafka addrs 未配置，跳过冒烟: %v", err)
		}
		t.Fatal(err)
		return
	}

	for i := range 10 {
		msg := fmt.Sprintf("example data hello %d", i)
		if err := pusher.Produce(ctx, consumer.TopicExampleData, []byte(msg)); nil != err {
			t.Fatal(err)
			return
		}
	}
}
