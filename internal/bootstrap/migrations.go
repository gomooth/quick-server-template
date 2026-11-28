package bootstrap

import (
	"context"
	"fmt"

	"server-api/internal/config"
	"server-api/internal/database"
	"server-api/internal/global"
	"server-api/internal/registry"
	"server-api/internal/store/auditstore"
	"server-api/internal/store/failedstore"
	"server-api/internal/store/langstore"
)

// registerPlatformMigrations 登记平台设施的迁移（表所有权归各 store；
// bootstrap 作为平台组合点转手注册——store 保持 gorm-only 叶子纪律，
// 避免 store → registry → gin 的耦合与潜在 import 环）。
// cnf 为启动态配置快照（Boot 时 config.Current() 传入）：audit 表登记随
// 启动态门控——enabled=false（缺省）不登记不建表；运行期热开仅恢复采集
// 写入、表不补建（写入失败走丢批路径，见 internal/audit 的 writer.persist）。
func registerPlatformMigrations(cnf *config.ProjectConfig) {
	for _, tables := range platformMigrateTables(cnf) {
		registry.RegisterMigration(func(_ context.Context) error {
			return migratePlatformTables(tables)
		})
	}
}

// platformMigrateTables 平台迁移表集（门控可测抽取）：failedstore/langstore
// 恒登记；auditstore 仅在 [server.admin].audit.enabled 启动态开启时纳入
// （用户裁定 2026-11-28：默认关、显式开、false 不迁移——缺省零值即关，
// 全新库不建 audit_logs 表）。
func platformMigrateTables(cnf *config.ProjectConfig) []map[any]string {
	tables := []map[any]string{
		failedstore.MigrateTables(),
		langstore.MigrateTables(),
	}
	if cnf.Server.Admin.Audit.Enabled {
		tables = append(tables, auditstore.MigrateTables())
	}
	return tables
}

// migratePlatformTables 执行一组「模型 → 表说明」的 AutoMigrate。
func migratePlatformTables(tables map[any]string) error {
	db, err := global.Database().Get("platform")
	if err != nil {
		return fmt.Errorf("platform migrate: get db failed: %w", err)
	}
	for table, comment := range tables {
		if err := database.AutoMigrateWithComment(db, table, comment); err != nil {
			return fmt.Errorf("platform migrate %T failed: %w", table, err)
		}
	}
	return nil
}
