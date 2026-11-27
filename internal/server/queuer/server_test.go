package queuer

import (
	"context"
	"log"
	"os"
	"testing"

	"github.com/gomooth/mq"

	"server-api/internal/config"
	"server-api/internal/mqhelper"
	"server-api/internal/registry"
	"server-api/testhelper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMain 统一初始化测试环境（失败闭环命令测试需 DB：SetupTestWithDB 超集形态）。
func TestMain(m *testing.M) {
	if err := testhelper.SetupTestWithDB(); err != nil {
		log.Printf("skip queuer tests: setup failed: %v", err)
		os.Exit(0)
	}
	code := m.Run()
	testhelper.Cleanup()
	os.Exit(code)
}

// TestHttpsqsEngineWired httpsqs 引擎已接线（消灭 "not wired yet"，
// spec 吸收 production-ready item 4）：查表构造成功即锚定。
func TestHttpsqsEngineWired(t *testing.T) {
	saved := config.Current().Consumer.HTTPSQS.Addr
	config.Current().Consumer.HTTPSQS.Addr = "127.0.0.1:1818"
	t.Cleanup(func() { config.Current().Consumer.HTTPSQS.Addr = saved })

	svr, err := mqhelper.BuildEngine("httpsqs")
	require.NoError(t, err, "httpsqs 引擎应可构造（不再 not-wired）")
	require.NotNil(t, svr)
}

// TestBuildEngineUnknown 非法引擎名启动报错语义保留（spec §13-7）。
func TestBuildEngineUnknown(t *testing.T) {
	_, err := mqhelper.BuildEngine("nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nope")
}

// TestFilterConsumersHttpsqs 引擎过滤含 httpsqs 登记项
// （registry 登记为本测试进程内全局态，仅影响本包测试）。
func TestFilterConsumersHttpsqs(t *testing.T) {
	registry.RegisterConsumer(registry.Consumer{
		Engine: "httpsqs",
		Topic:  "test-httpsqs-wired",
		Handle: func(ctx context.Context, topic string, payload []byte) error { return nil },
	})

	entries := filterConsumers("httpsqs")
	require.NotEmpty(t, entries, "httpsqs 引擎应能过滤出登记消费者")
	found := false
	for _, c := range entries {
		if c.Topic == "test-httpsqs-wired" {
			found = true
		}
	}
	assert.True(t, found, "登记的 httpsqs 消费者应出现在过滤结果")
}

// TestFilterConsumersByEngine 按引擎过滤：只启动匹配引擎的消费者项（自 c460b2c 恢复）。
func TestFilterConsumersByEngine(t *testing.T) {
	registry.RegisterConsumer(registry.Consumer{Engine: "redis", Topic: "q-redis"})
	registry.RegisterConsumer(registry.Consumer{Engine: "kafka", Topic: "q-kafka"})

	got := filterConsumers("redis")
	require.NotEmpty(t, got)
	for _, c := range got {
		assert.Equal(t, "redis", normalizeEngine(c.Engine))
	}

	assert.Empty(t, filterConsumers("httpsqs-x-none"))
}

// TestNormalizeEngine 引擎名归一：空值默认 redis，大小写不敏感（自 c460b2c 恢复）。
func TestNormalizeEngine(t *testing.T) {
	assert.Equal(t, "redis", normalizeEngine(""))
	assert.Equal(t, "redis", normalizeEngine("Redis"))
	assert.Equal(t, "kafka", normalizeEngine(" KAFKA "))
}

// TestStartRejectsUnknownEngine Start 集成路径上非法引擎值报错而非静默跳过
// （自 c460b2c 恢复；终审 Important #4：filter 先行曾令报错分支不可达）。
func TestStartRejectsUnknownEngine(t *testing.T) {
	saved := config.Current().Consumer.Engine
	config.Current().Consumer.Engine = "reids"
	t.Cleanup(func() { config.Current().Consumer.Engine = saved })

	svr := New(context.Background())
	err := svr.Start(context.Background())
	assert.Error(t, err, "非法引擎值应启动报错（不静默空转）")
}

// TestQueuerShutdownReleasesProducer queuer 关闭时释放 producer
// （自 c460b2c 恢复；GetProducer 懒 Start 后假地址 fail-fast，
// 改 fake 生产者工厂锚定释放语义——连接语义由 mqhelper/驱动仓测试覆盖）。
func TestQueuerShutdownReleasesProducer(t *testing.T) {
	t.Cleanup(func() {})
	mqhelper.RegisterProducer("test-release", func() (mq.IProducer, error) {
		return &fakeReleaseProducer{}, nil
	})

	// 消费引擎用专属「无消费者」假引擎走 skip 路径（全局 registry 有其他测试
	// 累积的 redis/kafka 登记项，真引擎会走 Start 拨号）
	mqhelper.RegisterEngine("test-skip-release-engine", func() (mq.IConsumeServer, error) {
		return &fakeConsumeServerShell{}, nil
	})

	savedPE := config.Current().Producer.Engine
	savedCE := config.Current().Consumer.Engine
	config.Current().Producer.Engine = "test-release"
	config.Current().Consumer.Engine = "test-skip-release-engine"
	t.Cleanup(func() {
		config.Current().Producer.Engine = savedPE
		config.Current().Consumer.Engine = savedCE
	})

	p, err := mqhelper.GetProducer()
	require.NoError(t, err)
	require.NotNil(t, p)

	svr := New(context.Background())
	require.NoError(t, svr.Start(context.Background())) // 无匹配消费者 → skip 路径
	require.NoError(t, svr.Shutdown(context.Background()))

	_, err = mqhelper.GetProducer()
	assert.Error(t, err, "queuer 关闭应已释放 producer（禁止复用已关闭实例）")
}

// fakeReleaseProducer 无状态假生产者（释放语义锚定）。
type fakeReleaseProducer struct{}

func (f *fakeReleaseProducer) Start(ctx context.Context) error    { return nil }
func (f *fakeReleaseProducer) Shutdown(ctx context.Context) error { return nil }
func (f *fakeReleaseProducer) Produce(ctx context.Context, dest string, message []byte, opts ...mq.ProduceOption) error {
	return nil
}
func (f *fakeReleaseProducer) ProduceBatch(ctx context.Context, dest string, messages [][]byte, opts ...mq.ProduceOption) error {
	return nil
}

// TestRabbitEngineWired rabbit 引擎已接线（engines.go 注册，Review Focus 4 锚）。
func TestRabbitEngineWired(t *testing.T) {
	saved := config.Current().Consumer.RabbitMQ.URL
	config.Current().Consumer.RabbitMQ.URL = "amqp://127.0.0.1:5672/"
	t.Cleanup(func() { config.Current().Consumer.RabbitMQ.URL = saved })

	svr, err := mqhelper.BuildEngine("rabbitmq")
	require.NoError(t, err, "rabbitmq 引擎应可构造")
	require.NotNil(t, svr)
}

// TestFilterConsumersRabbitmq rabbitmq 引擎过滤（自登记形态）。
func TestFilterConsumersRabbitmq(t *testing.T) {
	registry.RegisterConsumer(registry.Consumer{
		Engine: "rabbitmq",
		Topic:  "test-rabbit-wired",
		Handle: func(ctx context.Context, topic string, payload []byte) error { return nil },
	})

	entries := filterConsumers("rabbitmq")
	require.NotEmpty(t, entries, "rabbitmq 引擎应能过滤出登记消费者")
}


// fakeConsumeServerShell IConsumeServer 空壳（skip 路径引擎壳）。
type fakeConsumeServerShell struct{}

func (f *fakeConsumeServerShell) Register(dest string, handler mq.IHandler, opts ...mq.RegisterOption) error {
	return nil
}
func (f *fakeConsumeServerShell) Start(ctx context.Context) error    { return nil }
func (f *fakeConsumeServerShell) Shutdown(ctx context.Context) error { return nil }
func (f *fakeConsumeServerShell) HealthCheck(ctx context.Context) error {
	return nil
}
func (f *fakeConsumeServerShell) Count() uint { return 0 }
