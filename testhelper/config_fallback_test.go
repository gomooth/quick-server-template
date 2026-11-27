package testhelper_test

import (
	"os"
	"path/filepath"
	"testing"

	"server-api/internal/global"
	"server-api/testhelper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSetupFallsBackToExampleCopy 验证 fresh clone 场景（无 config.toml）：
// 查找链落空时回退空路径，走 ParseConfig 的 example 自动复制，而非静默跳过
// （终审 Important #6：此前整包 DB 用例静默 skip 造成误导性绿灯）。
func TestSetupFallsBackToExampleCopy(t *testing.T) {
	root, err := testhelper.FindProjectRoot()
	require.NoError(t, err)

	confPath := filepath.Join(root, "storage", "config", "config.toml")
	backup := confPath + ".fallback-test.bak"

	// 模拟 fresh clone：移走本地 config.toml
	renameAway := func() {
		if _, err := os.Stat(confPath); err == nil {
			require.NoError(t, os.Rename(confPath, backup))
		}
	}
	restore := func() {
		_ = os.Remove(confPath) // 自动复制产物
		if _, err := os.Stat(backup); err == nil {
			_ = os.Rename(backup, confPath)
		}
	}
	renameAway()
	t.Cleanup(restore)

	opts := testhelper.DefaultSetupOptions()
	opts.ConfigPath = ""
	err = testhelper.SetupTestWithOptions(opts)
	require.NoError(t, err, "查找落空应回退 example 自动复制而非报错")

	assert.NotEmpty(t, global.Config().App.ID, "配置应已从 example 复制加载")
}
