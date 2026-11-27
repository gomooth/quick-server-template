package bootstrap

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"server-api/internal/config"
	"server-api/internal/global"
	"server-api/internal/registry"
	"server-api/internal/telemetry"
	"server-api/testhelper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

// TestMain 统一初始化集成测试环境。无数据库时跳过整个包，而非视为失败。
func TestMain(m *testing.M) {
	if err := testhelper.SetupTestWithDB(); err != nil {
		log.Printf("skip boot tests: db unavailable: %v", err)
		os.Exit(0)
	}
	// bootstrap.Command 会完整重跑 initialize（含 DB 注册），
	// 先注销探测性注册，避免 "platform database duplicate registration"
	_ = global.Database().Unregister("platform")

	// 测试配置内存态开 trace（SampleRatio=1 全采样）：initialize 会重解析
	// 配置文件（无 [app.trace] 段，Enabled=false），而 Init 遇关闭配置不拆
	// 既有 provider（Task 4 契约），故此处装配的 provider 贯穿整个测试进程
	// （本包用例不 Reset）。TestMain 只跑一次，幂等由 Task 4 保证。
	config.Current().App.Trace = config.Trace{Enabled: true, SampleRatio: 1}
	if err := telemetry.Init(); err != nil {
		log.Fatalf("telemetry init failed: %v", err)
	}

	code := m.Run()
	testhelper.Cleanup()
	os.Exit(code)
}

// TestCommandRegistryAndRelease 单次 Command 调用验证两个契约
// （global.Release 为进程终态，单进程内 Command 只能调用一次，故合并）：
// 1. 命令经 registry 发现并执行，args 以 map 形态透传（spec §9.11）；
// 2. 执行完成后调用 global.Release 释放资源（spec §13-4：原实现从不释放）。
func TestCommandRegistryAndRelease(t *testing.T) {
	called := make(chan struct{}, 1)
	registry.RegisterCommand(registry.Command{
		Name: "test-registry-cmd",
		Run: func(ctx context.Context, args map[string]string) error {
			assert.Equal(t, "v1", args["k1"])
			// cmd 根 span 契约（tracer "cmd"、span 名 "cmd <name>"）：
			// 执行 ctx 应挂 recording span
			assert.True(t, trace.SpanFromContext(ctx).IsRecording(),
				"cmd 执行 ctx 应含 recording 根 span")
			called <- struct{}{}
			return nil
		},
	})

	released := false
	global.RegisterRelease(func(ctx context.Context) error {
		released = true
		return nil
	})

	confPath, err := testhelper.GetTestConfigPath()
	require.NoError(t, err)

	require.NoError(t, Command(Param{
		ConfigFilename: confPath,
		CMDParam: &CMDBootParam{
			Name: "test-registry-cmd",
			Args: []string{"k1:v1"},
		},
	}))

	select {
	case <-called:
		// 命令已经 registry 执行
	case <-time.After(3 * time.Second):
		t.Fatal("命令未经 registry 执行")
	}

	assert.True(t, released, "Command 返回前应执行 global.Release")
}
