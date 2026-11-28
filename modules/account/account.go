// Package account 用户·角色·权限领域模块（spec §8）：
// 一切用户资产（模型/DAO/缓存/枚举/错误码）归本模块私有，
// 其他模块仅可经 facade.go 的只读接口与角色常量消费。
package account

import (
	"context"
	"fmt"

	"server-api/internal/global"
	"server-api/internal/registry"
	"server-api/modules/account/adminapi"
	"server-api/modules/account/internal/helper"
	"server-api/modules/account/openapi"
	"server-api/modules/account/userapi"

	auditapi "server-api/shared/audit/api"
	healthapi "server-api/shared/health/api"

	"github.com/gin-gonic/gin"
	fwmod "github.com/gomooth/framework/module"
)

// module 模块生命周期协议实现（私有；装配清单经 Module 消费其两个相位）。
type module struct{}

// Register 装配入口：登记三面路由、启动钩子（由 modules/modules.go 清单调用）。
func (m *module) Register() {
	// 用户端端口：健康检查 + 用户端路由
	registry.RegisterRoutes(registry.PortUser, healthapi.Register)
	registry.RegisterRoutes(registry.PortUser, userapi.Register)

	// 管理端端口：健康检查 + 管理端路由（两端口为独立引擎，各自挂载健康检查）
	registry.RegisterRoutes(registry.PortAdmin, healthapi.Register)
	registry.RegisterRoutes(registry.PortAdmin, adminapi.Register)

	// 管理端端口：审计日志查询面代挂（跨领域平台能力无模块归属，account 代挂
	// ——health 同构；production-ready item 8）。审计采集在 adminport 平台层
	// 恒挂（internal/audit.Mount），查询面挂 AdminGuard 组（RoleSuper 可查）
	registry.RegisterRoutes(registry.PortAdmin, func(r *gin.Engine) {
		g := r.Group("/admin", helper.AdminGuard()...)
		auditapi.Register(g)
	})

	// 三方开放面
	registry.RegisterRoutes(registry.PortOpenAPI, openapi.Register)

	// 迁移钩子：表所有权归模块（DDL 权威 = 操作模型，单一定义）
	registerMigration()

	// 启动钩子：数据库连接预检（spec §9.5——DAO 工厂吞错的启动期防线，
	// 连接配置错在启动期报明确错误，而非潜伏到首个请求 nil panic）
	registry.RegisterBootHook(func(ctx context.Context) error {
		if err := dbPrecheck(); err != nil {
			return err
		}
		return SeedAdmin(global.Config().App.Admin.Account, global.Config().App.Admin.Password)
	})
}

// dbPrecheck 启动期校验模块数据库连接可用（DAO 工厂不返回 error 的补偿防线）。
func dbPrecheck() error {
	if _, err := global.Database().Get(dbName()); err != nil {
		return fmt.Errorf("account module db connect %q unavailable: %w", dbName(), err)
	}
	return nil
}

// Release 释放模块资源（当前无模块级资源）。
func (m *module) Release(ctx context.Context) error {
	return nil
}

// Module 模块生命周期实例（清单唯一消费；本行即编译期闭环点：缺任一方法编译失败）。
var Module fwmod.IModule = &module{}
