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
	"server-api/modules/account/openapi"
	"server-api/modules/account/userapi"

	healthapi "server-api/shared/health/api"
)

// Register 装配入口：登记三面路由、启动钩子与释放钩子（由 modules/modules.go 清单调用）。
func Register() {
	// 用户端端口：健康检查 + 用户端路由
	registry.RegisterRoutes(registry.PortUser, healthapi.Register)
	registry.RegisterRoutes(registry.PortUser, userapi.Register)

	// 管理端端口：健康检查 + 管理端路由（两端口为独立引擎，各自挂载健康检查）
	registry.RegisterRoutes(registry.PortAdmin, healthapi.Register)
	registry.RegisterRoutes(registry.PortAdmin, adminapi.Register)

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

	// 模块资源释放挂进 global 释放链（LIFO）
	global.RegisterRelease(func(_ context.Context) error { return Release() })
}

// dbPrecheck 启动期校验模块数据库连接可用（DAO 工厂不返回 error 的补偿防线）。
func dbPrecheck() error {
	if _, err := global.Database().Get(dbName()); err != nil {
		return fmt.Errorf("account module db connect %q unavailable: %w", dbName(), err)
	}
	return nil
}

// Release 释放模块资源（当前无模块级资源）。
func Release() error {
	return nil
}
