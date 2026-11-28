package account

import (
	"context"

	"server-api/internal/config"
	"server-api/modules/account/internal/attr"
	"server-api/modules/account/internal/dao"

	fwmod "github.com/gomooth/framework/module"
)

// IFacade 跨模块只读契约（模块唯一对外出口，spec §8 红线：model 不跨模块）。
type IFacade interface {
	fwmod.IFacade // 家族封印基座（spec §3.4）

	// NOTE: 新增跨模块只读出口加在此处之前
	UserBriefs(ctx context.Context, ids ...int64) ([]UserBrief, error)
	HasAnyRole(ctx context.Context, userID int64, roles ...string) (bool, error)
	RoleName(genre uint8) string
}

// Facade 模块唯一对外能力入口（零业务状态；测试替身唯一可换点，仅测试可赋值）。
var Facade IFacade = &facade{}

// facade 私有实现（嵌入家族基座；返回类型不得携带 gorm model）。
type facade struct{ fwmod.Facade }

// dbName 模块使用的数据库连接名（[modules.account].db_connect，默认 platform，spec §9.7）。
func dbName() string {
	if m, ok := config.Current().Modules["account"]; ok && m.DBConnect != "" {
		return m.DBConnect
	}
	return "platform"
}

// 角色常量与解析：权威定义在 internal/attr/role.go，此处为跨模块只读出口。
const (
	RoleUser  = attr.RoleUser  // 用户
	RoleSuper = attr.RoleSuper // 超级管理员
)

// UserBrief 用户简要信息（跨模块只读消费的唯一形态，spec §8 红线：model 不跨模块）。
type UserBrief struct {
	ID       int64
	Nickname string
	Roles    []string
}

// UserBriefs 按 ID 批量取用户简要信息。
func (f *facade) UserBriefs(ctx context.Context, ids ...int64) ([]UserBrief, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	uids := make([]uint, 0, len(ids))
	for _, id := range ids {
		uids = append(uids, uint(id))
	}

	users, err := dao.BriefUsers(ctx, uids)
	if err != nil {
		return nil, err
	}

	out := make([]UserBrief, 0, len(users))
	for _, u := range users {
		roles := make([]string, 0, len(u.UserRoles))
		for _, r := range u.UserRoles {
			roles = append(roles, f.RoleName(r.Genre))
		}
		out = append(out, UserBrief{
			ID:       int64(u.ID),
			Nickname: u.Nickname,
			Roles:    roles,
		})
	}
	return out, nil
}

// HasAnyRole 判断用户是否持有任一角色（角色名为 "user"/"super"）。
func (f *facade) HasAnyRole(ctx context.Context, userID int64, roles ...string) (bool, error) {
	genres := make([]uint8, 0, len(roles))
	for _, r := range roles {
		switch r {
		case "super":
			genres = append(genres, uint8(attr.RoleSuper))
		default:
			genres = append(genres, uint8(attr.RoleUser))
		}
	}
	if len(genres) == 0 {
		return false, nil
	}

	return dao.UserHasGenre(ctx, uint(userID), genres)
}

// RoleName 角色字符串（"user"/"super"）。
func (f *facade) RoleName(genre uint8) string {
	if attr.Role(genre) == attr.RoleSuper {
		return "super"
	}
	return "user"
}
