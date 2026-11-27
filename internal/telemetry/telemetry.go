// Package telemetry 进程级可观测性装配：读取 [app.trace] 配置构建
// OTel sdk TracerProvider（ParentBased + TraceIDRatioBased 采样、可选
// OTLP 导出），并注册进 pkg framework/telemetry 全局（第三方库经
// otel 全局 TracerProvider/MeterProvider 同步受益）。
//
// 依赖方向：config + pkg；不依赖 internal/global——Release 生命周期
// 注册（Shutdown 挂钩）在平台装配层完成。
package telemetry

import (
	"context"
	"log/slog"
	"strings"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"server-api/internal/config"

	pkgtelemetry "github.com/gomooth/pkg/framework/telemetry"
)

// otelProvider 自实现 pkgtelemetry.Provider：TracerProvider 返回 sdk
// provider，Meter/Logger 返回 noop（指标与日志信号不在本任务范围）。
type otelProvider struct {
	tp *sdktrace.TracerProvider
}

var _ pkgtelemetry.Provider = (*otelProvider)(nil)

func (p *otelProvider) TracerProvider() trace.TracerProvider { return p.tp }
func (p *otelProvider) MeterProvider() metric.MeterProvider {
	return metricnoop.NewMeterProvider()
}

// LoggerProvider 返回 nil（pkg 契约：可选信号，可能为 nil）。
func (p *otelProvider) LoggerProvider() log.LoggerProvider { return nil }

func (p *otelProvider) Shutdown(ctx context.Context) error { return p.tp.Shutdown(ctx) }

var (
	mu      sync.Mutex
	current *otelProvider
)

// Init 装配全局可观测性。幂等：重复调用先 Shutdown 旧 provider（flush
// 已积压 span）再建新的。Trace.Enabled=false 时零副作用返回 nil，
// pkg 全局保持 noop provider（零开销）。
func Init() error {
	cnf := config.Current().App.Trace
	if !cnf.Enabled {
		return nil
	}

	mu.Lock()
	defer mu.Unlock()

	if current != nil {
		_ = current.Shutdown(context.Background())
		current = nil
		pkgtelemetry.SetProvider(nil)
	}

	opts := []sdktrace.TracerProviderOption{
		// 采样决策独立于 processor：endpoint 空时 span 仍按此 recording，仅不上报
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(clampRatio(cnf.SampleRatio)))),
	}

	// endpoint 非空才注册导出：http:// 前缀剥离后取 host:port（明文传输，
	// 生产走内网或反代终结 TLS）；https:// 前缀同样剥离 scheme 但走 TLS
	// （不传 WithInsecure——生产自签需反代终结或系统信任证书）
	endpoint := cnf.OtlpEndpoint
	insecure := true
	if strings.HasPrefix(endpoint, "https://") {
		insecure = false
		endpoint = strings.TrimPrefix(endpoint, "https://")
	} else {
		endpoint = strings.TrimPrefix(endpoint, "http://")
	}
	if endpoint != "" {
		exporterOpts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(endpoint)}
		if insecure {
			exporterOpts = append(exporterOpts, otlptracehttp.WithInsecure())
		}
		exp, err := otlptracehttp.New(context.Background(), exporterOpts...)
		if err != nil {
			return err
		}
		// sdk v1.44.0 的批量导出选项名为 WithBatcher（注册 BatchSpanProcessor）
		opts = append(opts, sdktrace.WithBatcher(exp))
	}

	p := &otelProvider{tp: sdktrace.NewTracerProvider(opts...)}
	current = p
	pkgtelemetry.SetProvider(p)

	// W3C TraceContext 跨服务传播（父 span 上下文随请求头接力）
	otel.SetTextMapPropagator(propagation.TraceContext{})

	// otel 内部错误（导出失败等）路由进 slog，替代默认 stderr 刷屏
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		slog.Error("otel error", "err", err)
	}))

	return nil
}

// Shutdown 关停当前 provider（flush OTLP 后）并将 pkg 全局复位为 noop。
// 幂等：未装配或已关停时仅复位全局，返回 nil。
func Shutdown(ctx context.Context) error {
	mu.Lock()
	defer mu.Unlock()

	if current == nil {
		pkgtelemetry.SetProvider(nil)
		return nil
	}

	err := current.Shutdown(ctx)
	current = nil
	pkgtelemetry.SetProvider(nil)
	return err
}

// Reset 重置全局态（仅测试用）：不 flush、直接清空包内 provider 并将
// pkg 全局复位 noop，避免用例间污染。
func Reset() {
	mu.Lock()
	defer mu.Unlock()

	current = nil
	pkgtelemetry.SetProvider(nil)
}

// clampRatio 采样率越界收敛：<0 视 0、>1 视 1。
func clampRatio(ratio float64) float64 {
	switch {
	case ratio < 0:
		return 0
	case ratio > 1:
		return 1
	default:
		return ratio
	}
}
