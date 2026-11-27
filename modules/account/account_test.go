package account

import (
	"log"
	"os"
	"testing"

	"server-api/internal/config"
	"server-api/testhelper"

	"github.com/stretchr/testify/assert"
)

func TestMain(m *testing.M) {
	if err := testhelper.SetupTestWithDB(); err != nil {
		log.Printf("skip account tests: db unavailable: %v", err)
		os.Exit(0)
	}
	code := m.Run()
	testhelper.Cleanup()
	os.Exit(code)
}

// TestDBPrecheck 验证模块数据库连接的启动期预检（spec §9.5：连接配置错误应在
// 启动期报明确错误，而非潜伏到首个请求 nil panic——终审 Important #1）。
func TestDBPrecheck(t *testing.T) {
	saved := config.Current().Modules
	t.Cleanup(func() { config.Current().Modules = saved })

	// 连接名配置错 → 预检报错
	config.Current().Modules = map[string]config.ModuleConfig{
		"account": {DBConnect: "not-exist"},
	}
	assert.Error(t, dbPrecheck(), "错误连接名应启动期报错")

	// 正确连接名 → 预检通过
	config.Current().Modules = map[string]config.ModuleConfig{
		"account": {DBConnect: "platform"},
	}
	assert.NoError(t, dbPrecheck())
}
