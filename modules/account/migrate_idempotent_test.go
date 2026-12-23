package account

import (
	"context"
	"testing"

	"github.com/gomooth/utils/userutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"server-api/internal/global"
	"server-api/modules/account/internal/attr"
	"server-api/modules/account/internal/dao"
	"server-api/modules/account/internal/model"
	"server-api/testhelper"
)

// 迁移幂等守护（sqlite 专属）：表内已有数据时再跑一次 migrate 不得重建任何表——
// 比对 sqlite_master 全部建表语句逐字不变，且依赖视图 vw_users 仍可查。
// 驱动按首行值回推列长度曾让二次 AutoMigrate 假判列差异而重建表、撞依赖视图。
func TestMigrateIdempotentAfterSeed(t *testing.T) {
	testhelper.SkipUnlessDialect(t, "sqlite")

	ctx := context.Background()
	db, err := global.Database().Get(dbName())
	require.NoError(t, err)

	// 装表建视图（用例自理，模板树 account 包形态；全包跑时此步幂等）
	require.NoError(t, migrate(ctx))

	// 自造数据：不依赖种子管理员（example 配置的密码缺省为空时种子不落）
	account := "migrate_idempotent_acc"
	require.NoError(t, dao.RemoveUserByAccountForTest(account))
	t.Cleanup(func() { require.NoError(t, dao.RemoveUserByAccountForTest(account)) })
	pwdHash, err := userutil.Sum("idempotent-pass-123")
	require.NoError(t, err)
	record := &model.User{
		Account:      account,
		Nickname:     "迁移幂等",
		Password:     pwdHash,
		State:        1,
		CheckedGenre: uint8(RoleUser),
	}
	require.NoError(t, dao.NewUser().Create(ctx, []int8{int8(RoleUser)}, record,
		&model.UserStat{FromPlatformID: attr.UserFromPlatformAccount}))

	tableDDLs := func() map[string]string {
		type row struct {
			Name string
			SQL  string
		}
		var rows []row
		require.NoError(t, db.Raw("SELECT name, sql FROM sqlite_master WHERE type = 'table' ORDER BY name").Scan(&rows).Error)
		out := make(map[string]string, len(rows))
		for _, r := range rows {
			out[r.Name] = r.SQL
		}
		return out
	}
	// 表 rootpage 快照：表被 DROP+CREATE 重建则 rootpage 必换——DDL 逐字比对
	// 抓不住「重建产物与原表逐字相同」的静默重建（列长度判别回归的形态），
	// rootpage 判别补位。migrate 链的视图每次 DROP+CREATE 重建属设计行为
	//（schema_version 随之 +2），不触碰表 rootpage，故不作 version 判别。
	tableRootPages := func() map[string]int64 {
		type row struct {
			Name     string
			RootPage int64
		}
		var rows []row
		require.NoError(t, db.Raw("SELECT name, rootpage FROM sqlite_master WHERE type = 'table' ORDER BY name").Scan(&rows).Error)
		out := make(map[string]int64, len(rows))
		for _, r := range rows {
			out[r.Name] = r.RootPage
		}
		return out
	}
	before := tableDDLs()
	require.Contains(t, before, "users")
	beforeRootPages := tableRootPages()

	require.NoError(t, migrate(ctx), "有数据时二次迁移不得失败")

	assert.Equal(t, beforeRootPages, tableRootPages(), "二次迁移不得重建任何表（rootpage 不得变化——静默重建必换数据页）")
	assert.Equal(t, before, tableDDLs(), "二次迁移不得重建任何表")
	var viewRows int64
	require.NoError(t, db.Raw("SELECT count(*) FROM vw_users").Scan(&viewRows).Error)
	assert.Positive(t, viewRows, "依赖视图须仍可查询")
}
