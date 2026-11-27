package mqhelper

import (
	"context"
	"fmt"
	"testing"

	"server-api/modules/example/consumer"
)

// TestKafkaPusherExample Kafka 生产者冒烟（需真实 Kafka；本地配置无 addrs 时报
// "kafka producer addrs not configured"，属环境门控）。
func TestKafkaPusherExample(t *testing.T) {
	ctx := context.Background()
	pusher, err := GetProducer()
	if err != nil {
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
