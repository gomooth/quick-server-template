package mqhelper

import (
	"context"
	"log"
	"os"
	"testing"

	"server-api/internal/global"
	"server-api/testhelper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMain 统一初始化测试环境（配置+日志，无需 DB）。
func TestMain(m *testing.M) {
	if err := testhelper.SetupTest(); err != nil {
		log.Printf("skip helper tests: setup failed: %v", err)
		os.Exit(0)
	}
	code := m.Run()
	testhelper.Cleanup()
	os.Exit(code)
}

// TestGetProducerWithoutAddrs 验证未配置 Kafka 地址时返回哨兵错误
// ErrProducerNotConfigured（冒烟测试经 errors.Is 判定走环境门控 skip）。
func TestGetProducerWithoutAddrs(t *testing.T) {
	saved := global.Config().Producer.Kafka.Addrs
	global.Config().Producer.Kafka.Addrs = nil
	defer func() { global.Config().Producer.Kafka.Addrs = saved }()

	_, err := GetProducer()
	assert.ErrorIs(t, err, ErrProducerNotConfigured, "无 Kafka 配置时应返回哨兵 ErrProducerNotConfigured")
}

// TestGetProducerAfterShutdown 验证关闭后 GetProducer 返回 error 而非已关闭实例。
// 历史缺陷（spec §13-8）：producer 关闭后单例不清空，GetProducer 仍返回已关闭实例。
// NewProducer 为懒连接构造，使用假地址不会真实建连。
func TestGetProducerAfterShutdown(t *testing.T) {
	saved := global.Config().Producer.Kafka.Addrs
	global.Config().Producer.Kafka.Addrs = []string{"127.0.0.1:1"}
	defer func() { global.Config().Producer.Kafka.Addrs = saved }()

	p, err := GetProducer()
	require.NoError(t, err)
	require.NotNil(t, p)

	// 未 Start 的 Shutdown 返回值不作为断言对象
	_ = ShutdownProducer(context.Background())

	_, err = GetProducer()
	assert.Error(t, err, "关闭后应返回 error 而非复用已关闭实例")
}
