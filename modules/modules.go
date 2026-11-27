// Package modules 模块装配清单（spec §9.9）：本文件由 mooth 独占维护，
// 无人手工编辑；新增/删除模块 = mooth 重生成此清单。
package modules

import (
	"server-api/internal/server/queuer"

	"server-api/modules/account"
	"server-api/modules/example"
	sharedlang "server-api/shared/lang"
)

// RegisterAll 登记全部模块（面/任务/命令/消费者/启动钩子）。
func RegisterAll() {
	account.Register()
	example.Register()

	// 平台级命令（shared 横切设施自带）
	sharedlang.RegisterCommands()

	// 平台级命令（失败闭环：failed:list/replay/mark，消费运行器域自带）
	queuer.RegisterCommands()
}
