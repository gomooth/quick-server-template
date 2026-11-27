// Package crontab 内部测试：验证 failedSaver 的链路传播（trace 延后清理
// T1）。pkg job v0.4.0 契约下回调收轮次 ctx——失败落库的 db span 以轮次
// span 为父（trace 树上失败原因与轮次上下文同链）。failedSaver 私有，
// 用例直调（内部测试包）。
package crontab

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"server-api/internal/config"
	"server-api/internal/global"
	"server-api/internal/telemetry"
	"server-api/testhelper"

	pkgtelemetry "github.com/gomooth/pkg/framework/telemetry"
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

// recorderProvider pkgtelemetry.Provider 测试替身（SpanRecorder 直挂 pkg
// 全局；形态沿 internal/telemetry/plugins_test.go 先例）。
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

// setupRecorder 装配断言用全局态并复位（t.Cleanup，纪律沿 plugins_test.go）。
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

// TestFailedSaverPersistsUnderJobSpan 失败落库挂轮次链路：fake 轮次 span 的
// ctx 传入 failedSaver，失败记录落库且 db create span 以轮次 span 为父。
func TestFailedSaverPersistsUnderJobSpan(t *testing.T) {
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}
	recorder := setupRecorder(t)

	// db span 开关先于 InitDataBase（插件构造时读取）
	config.Current().App.Trace = config.Trace{Enabled: true, DbSpan: true}
	if err := global.InitDataBase(); err != nil {
		t.Fatalf("InitDataBase 失败: %v", err)
	}

	// MySQL 持久库：先清同 job 残留（跨次运行幂等），用例尾再清
	db, err := global.Database().Get("platform")
	require.NoError(t, err, "platform 连接应可用")
	cleanFailedJobs := func() {
		_ = db.Exec("DELETE FROM failed_jobs WHERE job_name = ?", "job-x").Error
	}
	cleanFailedJobs()
	t.Cleanup(cleanFailedJobs)

	// fake 轮次 span（模拟 pkg job 每轮起的 SpanKindInternal span）
	ctx, round := pkgtelemetry.Tracer("job").Start(context.Background(), "fake-round")
	defer round.End()

	s := server{}
	s.failedSaver(ctx, "job-x", []string{"a"}, errors.New("boom"))

	var count int64
	require.NoError(t, db.Table("failed_jobs").Where("job_name = ?", "job-x").Count(&count).Error)
	assert.Equal(t, int64(1), count, "失败记录应落库")

	// db create span 的 parent 应即 fake 轮次 span
	var dbSpan sdktrace.ReadOnlySpan
	found := false
	for _, s := range recorder.Ended() {
		if s.Name() == "db create" {
			found, dbSpan = true, s
		}
	}
	require.True(t, found, "应存在 db create span")
	assert.Equal(t,
		round.SpanContext().SpanID(),
		dbSpan.Parent().SpanID(),
		"落库 db span 的父应为轮次 span",
	)
}

// TestFailedSaverPersistsUnderCancelledCtx 轮次超时/停机取消（v0.4.0：回调
// 收到的轮次 ctx 可能已 deadline/cancelled）：失败记录仍必须落库——
// failedSaver 内 WithoutCancel 兜底（失败记录恰在此路径最需留痕）。
func TestFailedSaverPersistsUnderCancelledCtx(t *testing.T) {
	if err := testhelper.SetupTest(); err != nil {
		t.Fatalf("SetupTest 失败: %v", err)
	}

	// 同进程 InitDataBase 只成功一次（dbmanager 全局注册幂等限制）：
	// 首用例已初始化时复用全局连接，仅容忍 duplicate registration
	if err := global.InitDataBase(); err != nil {
		if !strings.Contains(err.Error(), "duplicate registration") {
			t.Fatalf("InitDataBase 失败: %v", err)
		}
	}

	db, err := global.Database().Get("platform")
	require.NoError(t, err, "platform 连接应可用")
	cleanFailedJobs := func() {
		_ = db.Exec("DELETE FROM failed_jobs WHERE job_name = ?", "job-cancelled").Error
	}
	cleanFailedJobs()
	t.Cleanup(cleanFailedJobs)

	// 模拟 pkg job v0.4.0 超时轮次：deadline 已过的 ctx 传给回调
	tctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	time.Sleep(10 * time.Millisecond) // 确保 deadline 已过
	require.Error(t, tctx.Err(), "前置：模拟 ctx 应已超时")

	s := server{}
	s.failedSaver(tctx, "job-cancelled", nil, errors.New("timeout boom"))

	var count int64
	require.NoError(t, db.Table("failed_jobs").Where("job_name = ?", "job-cancelled").Count(&count).Error)
	assert.Equal(t, int64(1), count, "已取消 ctx 下失败记录仍应落库")
}
