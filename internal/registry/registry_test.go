package registry

import (
	"context"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// registry 为进程级状态：各测试使用独立端口/名称，互不串扰。

func TestRoutesOrderPerPort(t *testing.T) {
	// 复位注册表：复跑（-count=2）注册累积会炸数量断言
	t.Cleanup(ResetForTest)
	var order []string
	RegisterRoutes("test-user", func(r *gin.Engine) { order = append(order, "a") })
	RegisterRoutes("test-user", func(r *gin.Engine) { order = append(order, "b") })
	RegisterRoutes("test-admin", func(r *gin.Engine) { order = append(order, "c") })

	mounts := Routes("test-user")
	require.Len(t, mounts, 2)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	for _, m := range mounts {
		m(r)
	}
	assert.Equal(t, []string{"a", "b"}, order, "挂载顺序 = 注册顺序")
	assert.Len(t, Routes("test-admin"), 1)
	assert.Empty(t, Routes("test-none"), "未注册端口返回空")
}

func TestCommandRegisterAndDuplicate(t *testing.T) {
	// 注册即挂清理：消除复跑迭代间的跑序耦合（残留注册靠别用例互救）
	t.Cleanup(ResetForTest)
	RegisterCommand(Command{Name: "test-cmd", Run: func(ctx context.Context, args map[string]string) error {
		return nil
	}})
	// 重名注册：warn 跳过（沿用现状语义）
	RegisterCommand(Command{Name: "test-cmd", Run: func(ctx context.Context, args map[string]string) error {
		return nil
	}})

	got, ok := CommandByName("test-cmd")
	assert.True(t, ok)
	require.NotNil(t, got.Run)

	_, ok = CommandByName("test-missing")
	assert.False(t, ok)
}

func TestJobsAndConsumersRoundtrip(t *testing.T) {
	// 复位注册表：复跑（-count=2）注册累积会炸数量断言
	t.Cleanup(ResetForTest)
	RegisterJob(Job{Name: "test-job", Spec: "*/1 * * * *", Run: func(ctx context.Context) error {
		return nil
	}})
	jobs := Jobs()
	require.Len(t, jobs, 1)
	assert.Equal(t, "*/1 * * * *", jobs[0].Spec)

	RegisterConsumer(Consumer{
		Engine: "redis",
		Topic:  "test-topic",
		Group:  "test-group",
		Handle: func(ctx context.Context, topic string, payload []byte) error { return nil },
	})
	consumers := Consumers()
	require.Len(t, consumers, 1)
	assert.Equal(t, "redis", consumers[0].Engine)
	assert.Equal(t, "test-topic", consumers[0].Topic)
}

// TestMigrationRegistration 验证迁移钩子注册与执行顺序（迁移所有权分布式）。
func TestMigrationRegistration(t *testing.T) {
	// 注册即挂清理：消除复跑迭代间的跑序耦合（残留注册靠别用例互救）
	t.Cleanup(ResetForTest)
	RegisterMigration(func(ctx context.Context) error { return nil })
	RegisterMigration(func(ctx context.Context) error { return nil })

	var order []string
	RegisterMigration(func(ctx context.Context) error { order = append(order, "a"); return nil })
	RegisterMigration(func(ctx context.Context) error { order = append(order, "b"); return nil })

	for _, fn := range Migrations() {
		if err := fn(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	// 后注册的两个按序执行
	if len(order) != 2 || order[0] != "a" || order[1] != "b" {
		t.Fatalf("迁移钩子应按注册顺序执行: %v", order)
	}
}

func TestPortMiddlewaresOrderPerPort(t *testing.T) {
	// 复位注册表：复跑（-count=2）注册累积会炸数量断言
	t.Cleanup(ResetForTest)
	var calls []string
	RegisterPortMiddleware("test-fw-user", OrderFeature, func() []gin.HandlerFunc {
		calls = append(calls, "a")
		return []gin.HandlerFunc{func(c *gin.Context) {}}
	})
	RegisterPortMiddleware("test-fw-user", OrderFeature, func() []gin.HandlerFunc {
		calls = append(calls, "b")
		return nil // enabled=false 语义：返回 nil 不挂载
	})

	factories := PortMiddlewares("test-fw-user")
	require.Len(t, factories, 2)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	mounted := 0
	for _, f := range factories {
		if chain := f(); chain != nil {
			r.Use(chain...)
			mounted++
		}
	}
	assert.Equal(t, []string{"a", "b"}, calls, "取用顺序 = 注册顺序")
	assert.Equal(t, 1, mounted, "nil 返回的 factory 不挂载")
	assert.Empty(t, PortMiddlewares("test-fw-none"), "未注册端口返回空")
}

// TestPortMiddlewareOrder 面级件顺序契约：按（order, 注册序）稳定排序——
// 采集层（OrderCapture）必须外置于功能层（OrderFeature），同 order 保持
// 注册序。工厂调用时登记自身序号，按 PortMiddlewares 返回序逐一调用断言。
func TestPortMiddlewareOrder(t *testing.T) {
	// 注册即挂清理：消除复跑迭代间的跑序耦合（残留注册靠别用例互救）
	t.Cleanup(ResetForTest)
	var seq []int
	factory := func(id int) func() []gin.HandlerFunc {
		return func() []gin.HandlerFunc {
			seq = append(seq, id)
			return nil
		}
	}

	// 独立端口避免污染其他用例（PortOpenAPI 当前零注册）
	RegisterPortMiddleware(PortOpenAPI, OrderFeature, factory(1))
	RegisterPortMiddleware(PortOpenAPI, OrderCapture, factory(2))
	RegisterPortMiddleware(PortOpenAPI, OrderFeature, factory(3))

	for _, f := range PortMiddlewares(PortOpenAPI) {
		f() // 调用登记序号（返回 nil=禁用语义，与挂载无副作用）
	}
	want := []int{2, 1, 3}
	if len(seq) != len(want) {
		t.Fatalf("工厂调用序 want %v got %v", want, seq)
	}
	for i := range want {
		if seq[i] != want[i] {
			t.Fatalf("工厂调用序 want %v got %v", want, seq)
		}
	}
}
