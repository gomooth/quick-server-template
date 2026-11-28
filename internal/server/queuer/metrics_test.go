package queuer

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"server-api/internal/registry"
)

// 本文件为纯单测（production-ready item 7，消费打点注入缝 wrapConsume）：
// fake add + fake handle 直接驱动包装函数，不触碰真实 MQ/DB/otel——
// 打点语义（次数/attrs/err 透传）与基础设施解耦锚定于此。
// 包内 TestMain 的重档 setup 仅为 commands/server 既有用例服务，
// 本文件用例自身零基础设施依赖。

// consumeRecord fake add 捕获的一条打点（attrs 四维；次数由切片长度表达）。
type consumeRecord struct {
	engine  string
	topic   string
	group   string
	outcome string
}

// fakeConsumeAdd 返回捕获打点的 fake add 闭包（注入缝的测试替身）。
func fakeConsumeAdd(records *[]consumeRecord) func(engine, topic, group, outcome string) {
	return func(engine, topic, group, outcome string) {
		*records = append(*records, consumeRecord{engine: engine, topic: topic, group: group, outcome: outcome})
	}
}

// TestConsumeMetricsSuccess handle 成功：success 计一次，attrs 取自 Consumer
// 字段（engine/topic/group 原样照传——redis 引擎 group 空串可接受，brief 钉死）。
func TestConsumeMetricsSuccess(t *testing.T) {
	var records []consumeRecord

	c := registry.Consumer{Engine: "redis", Topic: "metrics.success-topic"}
	called := 0
	handle := wrapConsume(c, func(ctx context.Context, topic string, payload []byte) error {
		called++
		return nil
	}, fakeConsumeAdd(&records))

	err := handle(context.Background(), "metrics.success-topic", []byte(`{"k":"v"}`))

	require.NoError(t, err, "成功路径应透传 nil")
	assert.Equal(t, 1, called, "包装后 handle 应执行一次")
	require.Len(t, records, 1, "成功应计数一次")
	assert.Equal(t, consumeRecord{
		engine:  "redis",
		topic:   "metrics.success-topic",
		group:   "",
		outcome: outcomeSuccess,
	}, records[0])
}

// TestConsumeMetricsError handle 返回 error：error 计一次且原 err 原样透传
// （不吞不改——失败落库链路 failedHandler 的输入语义不受打点影响）。
func TestConsumeMetricsError(t *testing.T) {
	var records []consumeRecord

	c := registry.Consumer{Engine: "redis", Topic: "metrics.error-topic"}
	wantErr := errors.New("boom")
	handle := wrapConsume(c, func(ctx context.Context, topic string, payload []byte) error {
		return wantErr
	}, fakeConsumeAdd(&records))

	err := handle(context.Background(), "metrics.error-topic", []byte("bad-msg"))

	require.Error(t, err, "失败路径应返回 error")
	assert.Equal(t, wantErr, err, "原 err 应原样透传（不包装不吞）")
	require.Len(t, records, 1, "失败应计数一次")
	assert.Equal(t, consumeRecord{
		engine:  "redis",
		topic:   "metrics.error-topic",
		group:   "",
		outcome: outcomeError,
	}, records[0])
}

// TestConsumeMetricsGroupAttr kafka 形态：Consumer.Group 非空时 group 维度
// 照传（attrs 全部取自登记字段，与引擎接线无关）。
func TestConsumeMetricsGroupAttr(t *testing.T) {
	var records []consumeRecord

	c := registry.Consumer{Engine: "kafka", Topic: "metrics.group-topic", Group: "metrics-group"}
	handle := wrapConsume(c, func(ctx context.Context, topic string, payload []byte) error {
		return nil
	}, fakeConsumeAdd(&records))

	require.NoError(t, handle(context.Background(), "metrics.group-topic", []byte("m")))

	require.Len(t, records, 1, "应计数一次")
	assert.Equal(t, consumeRecord{
		engine:  "kafka",
		topic:   "metrics.group-topic",
		group:   "metrics-group",
		outcome: outcomeSuccess,
	}, records[0])
}
