package mqhelper

import (
	"context"
	"log"
	"os"
	"sync/atomic"
	"testing"

	"server-api/internal/global"
	"server-api/testhelper"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	mqredis "github.com/gomooth/mq-redis"
	"github.com/gomooth/mq"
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
// 假工厂形态（懒构造语义不变，不真实建连）。
func TestGetProducerAfterShutdown(t *testing.T) {
	t.Cleanup(func() { unregisterProducerForTest("test-shutdown") })
	RegisterProducer("test-shutdown", func() (mq.IProducer, error) {
		return &fakeProducer{id: 1}, nil
	})

	saved := global.Config().Producer.Engine
	global.Config().Producer.Engine = "test-shutdown"
	t.Cleanup(func() { global.Config().Producer.Engine = saved })
	resetProducerForTest(t)

	p, err := GetProducer()
	require.NoError(t, err)
	require.NotNil(t, p)

	// 未 Start 的 Shutdown 返回值不作为断言对象
	_ = ShutdownProducer(context.Background())

	_, err = GetProducer()
	assert.Error(t, err, "关闭后应返回 error 而非复用已关闭实例")
}

// fakeProducer 假生产者（计数构造次数以断言单例/独立语义）。
// 带字段：空结构体指针会被 Go 统一化（共享 zerobase 地址），Same/NotSame 失真。
type fakeProducer struct{ id int }

func (f *fakeProducer) Start(ctx context.Context) error             { return nil }
func (f *fakeProducer) Shutdown(ctx context.Context) error           { return nil }
func (f *fakeProducer) Produce(ctx context.Context, dest string, message []byte, opts ...mq.ProduceOption) error {
	return nil
}
func (f *fakeProducer) ProduceBatch(ctx context.Context, dest string, messages [][]byte, opts ...mq.ProduceOption) error {
	return nil
}

// TestGetProducerNoEngine [producer].engine 显式必填（Review Focus 1：
// 空值不得静默回退任何默认引擎——防存量 kafka 部署静默切换）。
func TestGetProducerNoEngine(t *testing.T) {
	saved := global.Config().Producer.Engine
	global.Config().Producer.Engine = ""
	t.Cleanup(func() { global.Config().Producer.Engine = saved })

	resetProducerForTest(t)
	_, err := GetProducer()
	assert.ErrorIs(t, err, ErrProducerNotConfigured, "engine 未配置应返回哨兵 ErrProducerNotConfigured")
}

// TestGetProducerLazySingleton 业务生产者懒构造单例。
func TestGetProducerLazySingleton(t *testing.T) {
	t.Cleanup(func() { unregisterProducerForTest("test-single") })
	var built atomic.Int32
	RegisterProducer("test-single", func() (mq.IProducer, error) {
		return &fakeProducer{id: int(built.Add(1))}, nil
	})

	saved := global.Config().Producer.Engine
	global.Config().Producer.Engine = "test-single"
	t.Cleanup(func() { global.Config().Producer.Engine = saved })
	resetProducerForTest(t)

	p1, err := GetProducer()
	require.NoError(t, err)
	p2, err := GetProducer()
	require.NoError(t, err)
	assert.Same(t, p1, p2, "GetProducer 应返回单例")
	assert.Equal(t, int32(1), built.Load(), "工厂只构造一次")
}

// TestEngineProducerIndependent replay 用的按引擎生产者：每次新构造、
// 与 GetProducer 单例互不复用（两段配置独立不投错总线的前提）。
func TestEngineProducerIndependent(t *testing.T) {
	t.Cleanup(func() { unregisterProducerForTest("test-bus") })
	RegisterProducer("test-bus", func() (mq.IProducer, error) {
		return &fakeProducer{id: 99}, nil
	})

	pa, err := EngineProducer("test-bus")
	require.NoError(t, err)
	pb, err := EngineProducer("test-bus")
	require.NoError(t, err)
	assert.NotSame(t, pa, pb, "EngineProducer 每次新构造")

	_, err = EngineProducer("nope-bus")
	assert.Error(t, err, "未注册引擎应报错")
}

// TestRegisterProducerDuplicatePanics 重复注册启动期暴露。
func TestRegisterProducerDuplicatePanics(t *testing.T) {
	t.Cleanup(func() { unregisterProducerForTest("dup-prod") })
	RegisterProducer("dup-prod", func() (mq.IProducer, error) { return &fakeProducer{id: 1}, nil })
	assert.Panics(t, func() {
		RegisterProducer("dup-prod", func() (mq.IProducer, error) { return &fakeProducer{id: 1}, nil })
	})
}

// resetProducerForTest 重置单例态（同包私有直访）。
func resetProducerForTest(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		producerMu.Lock()
		producer = nil
		producerShutdown = false
		producerMu.Unlock()
	})
	producerMu.Lock()
	producer = nil
	producerShutdown = false
	producerMu.Unlock()
}

func unregisterProducerForTest(name string) {
	producerMu.Lock()
	defer producerMu.Unlock()
	delete(producerRegistry, name)
}

// TestRedisProduceSmoke redis 引擎 produce 冒烟（miniredis 真链路；消费半环由
// mq-redis 仓测试覆盖，构成 produce↔consume 全环验证）。
func TestRedisProduceSmoke(t *testing.T) {
	mr := miniredis.RunT(t)

	t.Cleanup(func() { unregisterProducerForTest("redis") })
	RegisterProducer("redis", func() (mq.IProducer, error) {
		pc := global.Config().Producer.Redis
		return mqredis.NewProducer(mqredis.ProducerConfig{Addr: pc.Addr, Password: pc.Password, DB: pc.DB}), nil
	})

	savedEngine := global.Config().Producer.Engine
	savedAddr := global.Config().Producer.Redis.Addr
	global.Config().Producer.Engine = "redis"
	global.Config().Producer.Redis.Addr = mr.Addr()
	t.Cleanup(func() {
		global.Config().Producer.Engine = savedEngine
		global.Config().Producer.Redis.Addr = savedAddr
	})
	resetProducerForTest(t)

	p, err := GetProducer()
	require.NoError(t, err)
	require.NoError(t, p.Start(context.Background()))
	require.NoError(t, p.Produce(context.Background(), "smoke-topic", []byte("hello")))

	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	defer client.Close()
	n, err := client.LLen(context.Background(), "queue:smoke-topic").Result()
	require.NoError(t, err)
	require.Equal(t, int64(1), n, "produce 应落 redis 队列（成环 produce 半边）")
}

// TestRabbitPusherExample rabbit 生产者冒烟（需真实 broker；本地配置无 url 时
// skip 环境门控——同 kafka 冒烟形态）。
func TestRabbitPusherExample(t *testing.T) {
	if global.Config().Consumer.RabbitMQ.URL == "" && global.Config().Producer.RabbitMQ.URL == "" {
		t.Skip("rabbitmq url not configured, skip smoke")
	}

	savedEngine := global.Config().Producer.Engine
	savedURL := global.Config().Producer.RabbitMQ.URL
	global.Config().Producer.Engine = "rabbitmq"
	if global.Config().Producer.RabbitMQ.URL == "" {
		global.Config().Producer.RabbitMQ.URL = global.Config().Consumer.RabbitMQ.URL
	}
	t.Cleanup(func() {
		global.Config().Producer.Engine = savedEngine
		global.Config().Producer.RabbitMQ.URL = savedURL
	})
	resetProducerForTest(t)

	p, err := GetProducer()
	require.NoError(t, err)
	require.NoError(t, p.Start(context.Background()))
	require.NoError(t, p.Produce(context.Background(), "test-rabbit", []byte("smoke")))
}
