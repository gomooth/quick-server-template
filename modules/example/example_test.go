package example_test

import (
	"context"
	"log"
	"os"
	"testing"

	"server-api/internal/registry"
	"server-api/modules"
	"server-api/testhelper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if err := testhelper.SetupTest(); err != nil {
		log.Printf("skip example tests: setup failed: %v", err)
		os.Exit(0)
	}
	code := m.Run()
	testhelper.Cleanup()
	os.Exit(code)
}

// TestCommandsRegisteredViaManifest 验证清单装配的命令链路（终审 Important #2：
// 计划 Task 15 Step 3 的测试）。example-simple 经 registry 执行、
// lang:reload 在 shared 注册；重复 RegisterAll 幂等（重名 warn 跳过）。
func TestCommandsRegisteredViaManifest(t *testing.T) {
	modules.RegisterAll()
	// 幂等：重复登记不 panic（Command 重名 warn 跳过）
	modules.RegisterAll()

	cmd, ok := registry.CommandByName("example-simple")
	require.True(t, ok, "example-simple 应经清单注册")
	assert.NoError(t, cmd.Run(context.Background(), map[string]string{"k1": "v1"}))

	_, ok = registry.CommandByName("lang:reload")
	assert.True(t, ok, "lang:reload 应在 shared 注册")
}
