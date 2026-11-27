// Package mqhelper 之引擎注册表：消费引擎经 RegisterEngine 登记、
// queuer 运行器按 [consumer].engine 查表构造（spec §5.5）。
// 与 job/command/consumer 的 registry 模式同构；engines.go 为全仓
// 唯一驱动 wiring 点（删引擎 = 删两行 + go mod tidy）。
package mqhelper

import (
	"sync"

	"github.com/gomooth/xerror"

	"github.com/gomooth/mq"
)

// EngineFactory 引擎构造工厂（闭包绑定配置，返回可启动的消费服务）。
type EngineFactory func() (mq.IConsumeServer, error)

var (
	engineMu       sync.RWMutex
	engineRegistry = map[string]EngineFactory{}
)

// RegisterEngine 登记消费引擎工厂（重复注册 panic：装配错误启动期暴露）。
func RegisterEngine(name string, factory EngineFactory) {
	engineMu.Lock()
	defer engineMu.Unlock()

	if _, dup := engineRegistry[name]; dup {
		panic("mqhelper: duplicate consumer engine registered: " + name)
	}
	engineRegistry[name] = factory
}

// BuildEngine 按引擎名构造消费服务（未注册返回 error，不静默空转）。
func BuildEngine(name string) (mq.IConsumeServer, error) {
	engineMu.RLock()
	factory, ok := engineRegistry[name]
	engineMu.RUnlock()

	if !ok {
		return nil, xerror.Errorf("consumer engine not registered: %s", name)
	}
	return factory()
}
