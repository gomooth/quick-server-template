package bootstrap

import (
	"context"
	"fmt"

	"server-api/internal/database"
	"server-api/internal/global"
	"server-api/internal/registry"
	"server-api/internal/store/failedstore"
	"server-api/internal/store/langstore"
)

// registerPlatformMigrations 登记平台设施的迁移（表所有权归各 store；
// bootstrap 作为平台组合点转手注册——store 保持 gorm-only 叶子纪律，
// 避免 store → registry → gin 的耦合与潜在 import 环）。
func registerPlatformMigrations() {
	registry.RegisterMigration(func(ctx context.Context) error {
		db, err := global.Database().Get("platform")
		if err != nil {
			return fmt.Errorf("platform migrate: get db failed: %w", err)
		}

		for _, tables := range []map[any]string{
			failedstore.MigrateTables(),
			langstore.MigrateTables(),
		} {
			for table, comment := range tables {
				if err := database.AutoMigrateWithComment(db, table, comment); err != nil {
					return fmt.Errorf("platform migrate %T failed: %w", table, err)
				}
			}
		}
		return nil
	})
}
