// Package lang 内部测试：验证 langHandle 的链路传播（trace 延后清理 T2）。
// v0.4.0 契约下 langHandle 收请求 ctx——语言缓存查询（redis get）的 span
// 以请求 span 为父，错误翻译挂请求链路。
package lang

import (
	"context"
	"strings"
	"sync"
	"testing"

	pkgtelemetry "github.com/gomooth/framework/telemetry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/text/language"

	"server-api/internal/config"
	"server-api/internal/global"
	"server-api/internal/telemetry"
	"server-api/testhelper"
)

// recorderProvider pkgtelemetry.Provider 测试替身（形态沿 plugins_test.go 先例）。
type recorderProvider struct {
	tp trace.TracerProvider
}

var _ pkgtelemetry.Provider = (*recorderProvider)(nil)

func (p *recorderProvider) TracerProvider() trace.TracerProvider { return p.tp }
func (p *recorderProvider) MeterProvider() metric.MeterProvider {
	return metricnoop.NewMeterProvider()
}
func (p *recorderProvider) LoggerProvider() log.LoggerProvider { return nil }
func (p *recorderProvider) Shutdown(context.Context) error     { return nil }

// setupRecorder 装配断言用全局态并复位（t.Cleanup 纪律）。
func setupRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()

	recorder := tracetest.NewSpanRecorder()
	pkgtelemetry.SetProvider(&recorderProvider{
		tp: sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)),
	})
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(telemetry.Reset)

	return recorder
}

// TestLangHandlePropagatesSpan 请求 ctx 传入 langHandle 后，语言缓存查询
// （redis get，无值返空串无妨）的 span 以请求 span 为父。
func TestLangHandlePropagatesSpan(t *testing.T) {
	if testing.Short() {
		t.Skip("heavy tier：cache/redis 集成用例，-short 单测档跳过")
	}
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}
	recorder := setupRecorder(t)

	config.Current().App.Trace = config.Trace{Enabled: true, RedisSpan: true}
	if err := global.InitDataBase(); err != nil {
		t.Fatalf("InitDataBase 失败: %v", err)
	}

	ctx, reqSpan := pkgtelemetry.Tracer("http").Start(context.Background(), "fake-request")
	defer reqSpan.End()

	msg := langHandle()(ctx, 999999, language.Chinese) // 冷 code：与其他用例的 seed 隔离
	assert.Empty(t, msg, "redis 无值应返回空串（断言主体是 span 传播）")

	var redisSpan sdktrace.ReadOnlySpan
	found := false
	for _, s := range recorder.Ended() {
		if s.Name() == "redis get" {
			found, redisSpan = true, s
		}
	}
	require.True(t, found, "应存在 redis get span")
	assert.Equal(t,
		reqSpan.SpanContext().SpanID(),
		redisSpan.Parent().SpanID(),
		"缓存查询 span 的父应为请求 span",
	)
}

// TestLangHandleConcurrentDistinctCodes singleflight 合并键必须含 (lang,
// code)——并发不同 code 的查询各自取值（固定键会把首个请求的返回值发给
// 所有 waiter：错误文案串号，reviewer 发现的既有 bug）。
func TestLangHandleConcurrentDistinctCodes(t *testing.T) {
	if testing.Short() {
		t.Skip("heavy tier：cache/redis 集成用例，-short 单测档跳过")
	}
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}
	config.Current().App.Trace = config.Trace{Enabled: false}

	if err := global.InitDataBase(); err != nil {
		if !strings.Contains(err.Error(), "duplicate registration") {
			t.Fatalf("InitDataBase 失败: %v", err)
		}
	}

	// seed 两个消息 key（zh:100000 / zh:100001）——幂等
	cacheManager, err := global.StringCacheManager()
	require.NoError(t, err)
	_ = cacheManager.Set(context.Background(), "lang:zh:100000", "msg-a")
	_ = cacheManager.Set(context.Background(), "lang:zh:100001", "msg-b")
	// 种的键测试后清理：共享 Redis 里永不过期的残留键会误导排查
	// （生产请求经 Matcher 归一查 zh-CN 键，lang:zh:* 残留查不到但脏）
	t.Cleanup(func() {
		_ = cacheManager.Delete(context.Background(), "lang:zh:100000")
		_ = cacheManager.Delete(context.Background(), "lang:zh:100001")
	})

	fn := langHandle()

	// 并发两个不同 code：singleflight 窗口内固定键会让 B 拿到 A 的返回值
	var gotA, gotB string
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		gotA = fn(context.Background(), 100000, language.Chinese)
	}()
	go func() {
		defer wg.Done()
		<-start
		gotB = fn(context.Background(), 100001, language.Chinese)
	}()
	close(start)
	wg.Wait()

	assert.Equal(t, "msg-a", gotA, "code 100000 应取回自己的文案")
	assert.Equal(t, "msg-b", gotB, "code 100001 应取回自己的文案（不串号）")
}
