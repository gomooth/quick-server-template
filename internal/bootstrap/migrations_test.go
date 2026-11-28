package bootstrap

import (
	"fmt"
	"testing"

	"server-api/internal/config"
	"server-api/internal/registry"
	"server-api/internal/store/auditstore"
	"server-api/internal/store/failedstore"
	"server-api/internal/store/langstore"

	"github.com/stretchr/testify/assert"
)

// tableModelNames 展开表集为模型类型名（如 "*auditstore.auditLog"），
// 供门控断言逐表判别（registry 钩子不透明，表集是判别面）。
func tableModelNames(sets []map[any]string) []string {
	var names []string
	for _, tables := range sets {
		for table := range tables {
			names = append(names, fmt.Sprintf("%T", table))
		}
	}
	return names
}

// TestPlatformMigrateTablesAuditGate 迁移门控表集（用户裁定 2026-11-28：
// 默认关、显式开、false 不迁移）：enabled 零值/显式 false → 表集不含
// audit（不建 audit_logs 表）；显式 true → 含；failedstore/langstore
// 恒在不受门控影响。
func TestPlatformMigrateTablesAuditGate(t *testing.T) {
	auditModel := fmt.Sprintf("%T", auditstore.MigrateModels()[0]) // "*auditstore.auditLog"
	off := &config.ProjectConfig{}                                 // 缺省零值（TOML 未配置 audit 段）=关
	on := &config.ProjectConfig{}
	on.Server.Admin.Audit.Enabled = true

	t.Run("缺省零值=关：不含 audit 表", func(t *testing.T) {
		assert.NotContains(t, tableModelNames(platformMigrateTables(off)),
			auditModel, "默认关（用户裁定）：零值配置不迁移 audit_logs")
	})

	t.Run("显式 true=开：含 audit 表", func(t *testing.T) {
		assert.Contains(t, tableModelNames(platformMigrateTables(on)),
			auditModel, "显式 enabled=true 才迁移 audit_logs")
	})

	t.Run("failedstore/langstore 恒登记不受门控影响", func(t *testing.T) {
		always := tableModelNames([]map[any]string{
			failedstore.MigrateTables(), langstore.MigrateTables(),
		})
		for name, sets := range map[string][]map[any]string{
			"关": platformMigrateTables(off),
			"开": platformMigrateTables(on),
		} {
			names := tableModelNames(sets)
			for _, want := range always {
				assert.Contains(t, names, want,
					"audit %s：恒登记项 %s 不受门控影响", name, want)
			}
		}
	})
}

// TestRegisterPlatformMigrationsAuditGate 登记项门控（可测抽取的接线面）：
// audit 关 → 平台只登记恒登记钩子（failedstore/langstore 各一，registry
// 不含 audit 项）；audit 开 → 多登记一个 audit 钩子。
func TestRegisterPlatformMigrationsAuditGate(t *testing.T) {
	base := len(registry.Migrations())

	registerPlatformMigrations(&config.ProjectConfig{}) // 缺省零值=关
	assert.Equal(t, base+2, len(registry.Migrations()),
		"缺省关：平台登记 2 钩子（failedstore/langstore），registry 不含 audit 项")

	on := &config.ProjectConfig{}
	on.Server.Admin.Audit.Enabled = true
	registerPlatformMigrations(on)
	assert.Equal(t, base+2+3, len(registry.Migrations()),
		"显式开：平台登记 3 钩子（+auditstore）")
}
