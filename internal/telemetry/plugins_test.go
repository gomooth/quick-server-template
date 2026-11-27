// Package telemetry_test 验证 telemetry 接线件：GORM SQL span 插件
// （sqlite 内存库经 dbutil.WithGORMPlugin 注册，真跑一条 Raw 查询断言
// span）、go-redis ProcessHook 的命令级 span 包装、出站 traceparent
// 注入，以及 span 开关关闭时接线件返回 nil。
//
// 断言用 provider 以本地 SpanRecorder 直挂 pkg 全局（替代 Init 的全局态
// 以便断言）；TraceContext propagator 与生产同由测试侧设置，用例间经
// telemetry.Reset 复位。
package telemetry_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"server-api/internal/config"
	"server-api/internal/telemetry"
	"server-api/testhelper"

	"github.com/gomooth/pkg/framework/dbutil"
	pkgtelemetry "github.com/gomooth/pkg/framework/telemetry"
	"github.com/redis/go-redis/v9"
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
)

// recorderProvider pkgtelemetry.Provider 测试替身：TracerProvider 返回挂
// SpanRecorder 的本地 provider，Meter/Logger 与生产装配同形（noop/nil）。
type recorderProvider struct {
	tp trace.TracerProvider
}

var _ pkgtelemetry.Provider = (*recorderProvider)(nil)

func (p *recorderProvider) TracerProvider() trace.TracerProvider { return p.tp }
func (p *recorderProvider) MeterProvider() metric.MeterProvider {
	return metricnoop.NewMeterProvider()
}

// LoggerProvider 返回 nil（pkg 契约：可选信号，可能为 nil）。
func (p *recorderProvider) LoggerProvider() log.LoggerProvider { return nil }

func (p *recorderProvider) Shutdown(context.Context) error { return nil }

// setupRecorder 装配断言用全局态（替代 Init）：SpanRecorder provider 挂进
// pkg 全局、TraceContext propagator 就位（生产两态均由 Init 设置），返回
// recorder；t.Cleanup 经 telemetry.Reset 复位 pkg 全局。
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

// spanAttr 取 span 字符串属性值（键不存在时 ok=false）。
func spanAttr(span sdktrace.ReadOnlySpan, key string) (string, bool) {
	for _, kv := range span.Attributes() {
		if string(kv.Key) == key {
			return kv.Value.AsString(), true
		}
	}
	return "", false
}

// TestGormPluginCreatesQuerySpan DbSpan 开：插件经 dbutil.WithGORMPlugin
// 注册进 sqlite 内存库，一条 Raw 查询后 recorder 存在以 "db " 为前缀的
// span，且带属性 db.system="sqlite"。
func TestGormPluginCreatesQuerySpan(t *testing.T) {
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}
	recorder := setupRecorder(t)
	config.Current().App.Trace = config.Trace{Enabled: true, DbSpan: true}

	db, err := dbutil.Connect(
		&dbutil.Option{Name: "otel-db-span", Config: &dbutil.ConnectConfig{Driver: "sqlite", Dsn: "file::memory:?cache=shared"}},
		dbutil.WithGORMPlugin(telemetry.GormPlugin()),
	)
	require.NoError(t, err)

	var v int
	require.NoError(t, db.Raw("select 1 as v").Scan(&v).Error)
	assert.Equal(t, 1, v)

	var span sdktrace.ReadOnlySpan
	found := false
	for _, s := range recorder.Ended() {
		if strings.HasPrefix(s.Name(), "db ") {
			found, span = true, s
		}
	}
	require.True(t, found, "应存在以 \"db \" 为前缀的 span")

	system, ok := spanAttr(span, "db.system")
	require.True(t, ok, "span 应含属性 db.system")
	assert.Equal(t, "sqlite", system)
}

// TestRedisHookWrapsProcess RedisSpan 开：ProcessHook(next) 返回的闭包执行
// 时为命令包 "redis <cmd>" span——next 收到的 ctx 内 span 有效（SpanContext
// 合法且即被记录的该条 span）。
func TestRedisHookWrapsProcess(t *testing.T) {
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}
	recorder := setupRecorder(t)
	config.Current().App.Trace = config.Trace{Enabled: true, RedisSpan: true}

	hook := telemetry.RedisHook()
	require.NotNil(t, hook, "RedisSpan 开启时应返回 hook")

	cmd := redis.NewStringCmd(context.Background(), "get", "foo")
	var gotCtx context.Context
	next := func(ctx context.Context, _ redis.Cmder) error {
		gotCtx = ctx
		return nil
	}

	require.NoError(t, hook.ProcessHook(next)(context.Background(), cmd))

	sc := trace.SpanContextFromContext(gotCtx)
	assert.True(t, sc.IsValid(), "next 收到的 ctx 内 span 应有效")

	spans := recorder.Ended()
	require.Len(t, spans, 1)
	assert.Equal(t, "redis "+cmd.Name(), spans[0].Name())
	assert.Equal(t, sc.SpanID(), spans[0].SpanContext().SpanID(), "next ctx 中的 span 应即被记录的 span")
}

// TestInjectTraceHeaderWithSpan ctx 含 recording span：h 注入非空 traceparent。
func TestInjectTraceHeaderWithSpan(t *testing.T) {
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}
	setupRecorder(t)

	ctx, span := pkgtelemetry.Tracer("test").Start(context.Background(), "s")
	defer span.End()

	h := http.Header{}
	telemetry.InjectTraceHeader(ctx, h)
	assert.NotEmpty(t, h.Get("traceparent"), "含 recording span 的 ctx 应注入 traceparent")
}

// TestInjectTraceHeaderNoSpan 普通 ctx（无 span）：不注入 traceparent。
func TestInjectTraceHeaderNoSpan(t *testing.T) {
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}
	setupRecorder(t)

	h := http.Header{}
	telemetry.InjectTraceHeader(context.Background(), h)
	assert.Empty(t, h.Get("traceparent"), "无 span 的 ctx 不应注入 traceparent")
}

// TestPluginsDisabledReturnNil 开关关闭：Trace 整体未启用或对应 span 开关
// 关闭时，GormPlugin/RedisHook 返回 nil（调用侧判 nil 跳过装配）。
func TestPluginsDisabledReturnNil(t *testing.T) {
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}

	for _, cnf := range []config.Trace{
		{Enabled: true, DbSpan: false, RedisSpan: false},
		{Enabled: false, DbSpan: true, RedisSpan: true},
	} {
		config.Current().App.Trace = cnf
		assert.Nil(t, telemetry.GormPlugin(), "trace=%+v 时 GormPlugin 应返回 nil", cnf)
		assert.Nil(t, telemetry.RedisHook(), "trace=%+v 时 RedisHook 应返回 nil", cnf)
	}
}
