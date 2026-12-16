package user

import (
	"context"
	"log/slog"
	"slices"

	"github.com/gomooth/framework/dbquery"
	"github.com/gomooth/pkg/http/jwt"
	"github.com/gomooth/utils/userutil"
	"github.com/gomooth/xerror"
	"github.com/gomooth/xerror/xcode"

	"server-api/modules/account/internal/attr"
	"server-api/modules/account/internal/dao"
	"server-api/modules/account/internal/filter"
	"server-api/modules/account/internal/helper"
	"server-api/modules/account/internal/model"
	"server-api/shared/ecode"
)

type Service struct{}

// genresFromRequest 请求角色集转 DAO 入参：genre 0（RoleUser）是合法
// 角色直通；空列表由 request 校验与 DAO 双层拒绝（防误清角色）。
func genresFromRequest(in []uint8) []int8 {
	res := make([]int8, 0, len(in))
	for _, genre := range in {
		res = append(res, int8(genre))
	}
	return res
}

// checkedGenreFromRequest 请求角色集 → 当前选择角色（单值字段）：取提交角色
// 中的最大值，保证落在提交角色内（超管优先于普通用户），与种子管理员的
// 取值一致。空集返回 0——空集由请求校验与 DAO 入口拒绝，此处不裁决。
func checkedGenreFromRequest(in []uint8) uint8 {
	if len(in) == 0 {
		return 0
	}
	return slices.Max(in)
}

// checkedGenreOnModify 修改用户的当前选择角色：现值仍在新角色集内则保持，
// 否则取新角色集的最大值（与建用户同口径）。
func checkedGenreOnModify(current uint8, genres []uint8) uint8 {
	if slices.Contains(genres, current) {
		return current
	}
	return checkedGenreFromRequest(genres)
}

func (s *Service) Paginate(ctx context.Context, in *PaginateRequest) ([]*Entity, uint, error) {
	records, total, err := dao.NewVWUser().Paginate(ctx, dbquery.NewQuery(
		filter.User{
			AccountLike: in.Account,
			Keyword:     in.Keyword,
		},
		dbquery.WithSorts[filter.User](in.Sort),
		dbquery.WithOffsetPage[filter.User](in.Start, in.Limit),
	))
	if nil != err {
		return nil, 0, err
	}

	res := make([]*Entity, 0, len(records))
	for _, r := range records {
		res = append(res, toEntity(r))
	}

	return res, total, nil
}

func (s *Service) Create(ctx context.Context, in *CreateRequest) (*Entity, error) {
	// 判断重复：命中（err==nil）才折叠「已存在」；其余 DB 错误原样上抛
	//（连接故障误报「数据已存在」误导排障）
	if _, err := dao.NewVWUser().FirstByAccount(ctx, in.Account); err == nil {
		return nil, xerror.NewXCode(ecode.ErrorRecordExist)
	} else if !xerror.IsXCode(err, xcode.DBRecordNotFound) {
		return nil, err
	}

	pwd, err := userutil.Sum(in.Password)
	if nil != err {
		return nil, xerror.WrapWithXCode(err, ecode.ErrorPasswordFailed)
	}

	record := model.User{
		Account:      in.Account,
		Nickname:     in.Nickname,
		AvatarURL:    in.AvatarURL,
		Email:        in.Email,
		Password:     pwd,
		State:        1,
		CheckedGenre: checkedGenreFromRequest(in.Genres),
	}
	stat := model.UserStat{}
	if err := dao.NewUser().Create(ctx, genresFromRequest(in.Genres), &record, &stat); nil != err {
		return nil, xerror.WrapWithXCode(err, ecode.ErrorSavedData)
	}

	return reloadEntity(ctx, record.ID)
}

func (s *Service) Modify(ctx context.Context, id uint, in *ModifyRequest) (*Entity, error) {
	if id == 0 {
		return nil, xerror.NewXCode(ecode.ErrorBadRequest)
	}

	record, err := dao.NewVWUser().First(ctx, id, "UserRoles")
	if nil != err {
		return nil, xerror.WrapWithXCode(err, ecode.ErrorRequestData)
	}

	// 记写入前状态供落库后判定踢下线触发（禁用 / 降权即时失效——无状态
	// access 签发后不可吊销，封禁标记压平残余窗口）
	wasActive := record.State == 1
	hadSuper := record.HasRole(uint8(attr.RoleSuper))

	// 按列变更集：只带本次要写的资料列；当前选择角色按新角色集重算
	changes := dao.UserChanges{
		Account:      record.Account,
		Nickname:     in.Nickname,
		AvatarURL:    in.AvatarURL,
		Email:        in.Email,
		State:        in.State,
		CheckedGenre: checkedGenreOnModify(record.CheckedGenre, in.Genres),
	}

	// 修改名称
	if record.Account != in.Account {
		// 判断重复
		_, err := dao.NewVWUser().FirstByAccount(ctx, in.Account)
		if err == nil {
			return nil, xerror.NewXCode(ecode.ErrorRecordExist)
		} else if !xerror.IsXCode(err, xcode.DBRecordNotFound) {
			return nil, err
		}

		changes.Account = in.Account
	}

	// 如果密码不为空，则修改密码
	if len(in.Password) != 0 {
		pwd, err := userutil.Sum(in.Password)
		if nil != err {
			return nil, xerror.WrapWithXCode(err, ecode.ErrorPasswordFailed)
		}
		changes.Password = pwd
	}

	if err := dao.NewUser().Update(ctx, id, changes, genresFromRequest(in.Genres)); nil != err {
		return nil, xerror.WrapWithXCode(err, ecode.ErrorSavedData)
	}

	// 踢下线触发（对比写入前状态）：禁用、或持 super 角色被移出 super（降权）
	// 即时失效管理端会话；重新启用则撤封禁标记即时恢复。两分支互斥、踢下线
	// 优先：「重启用并降权」合并在一次修改时只踢不解——否则解封会抵消刚打的
	// 标记，禁用前签发的 access 在残余寿命内重新放行
	if (in.State == 0 && wasActive) || (hadSuper && !slices.Contains(in.Genres, uint8(attr.RoleSuper))) {
		kickAdminSessions(ctx, id)
	} else if in.State == 1 && !wasActive {
		helper.UnblockAdminUser(ctx, id)
	}

	return reloadEntity(ctx, id)
}

// kickAdminSessions 管理端即时踢下线：打短期封禁标记（无状态 access 寿命内
// 即 401），并清理管理端有状态会话与 refresh token 两个 store（只影响管理端，
// 用户端不连坐）。被降权用户在标记 TTL 内重新登录也会被同一标记挡在管理端外
// （标记按用户 id、不分新旧 token）——有意的安全取舍。Redis 未装配
// （ErrSessionRedisDisabled）静默降级——登录与刷新防线仍在数据库状态；其余
// 失败记 Warn 不阻断业务（不影响修改本身的成功）。落库已提交后请求可能随即
// 被取消：Redis 写与会话清理换用脱离取消的 ctx（踢下线不因请求取消静默落空），
// 日志仍挂原 ctx 保链路。
func kickAdminSessions(ctx context.Context, userID uint) {
	opCtx := context.WithoutCancel(ctx)
	helper.BlockAdminUser(opCtx, userID)

	for _, open := range []func() (jwt.StatefulStore, error){
		helper.AdminStatefulStore,
		helper.RefreshAdminStatefulStore,
	} {
		store, err := open()
		if err != nil {
			// Redis 未装配属合法形态（无状态登录不依赖会话 store），静默跳过
			if !xerror.IsErrorCode(err, helper.ErrSessionRedisDisabled.ErrorCode()) {
				slog.WarnContext(ctx, "kick admin sessions: open session store failed", "user_id", userID, "err", err)
			}
			continue
		}
		if err := store.Clean(opCtx, userID); err != nil {
			slog.WarnContext(ctx, "kick admin sessions: clean session store failed", "user_id", userID, "err", err)
		}
	}
}

// reloadEntity 落库后按主键重新加载用户（含角色关联）并转响应实体：响应
// 回显库内真实数据——角色行在事务内写入，创建时的内存记录不带角色关联、
// 修改时的记录还是写入前读出的角色集合。
func reloadEntity(ctx context.Context, id uint) (*Entity, error) {
	stored, err := dao.NewVWUser().First(ctx, id, "UserRoles")
	if nil != err {
		return nil, xerror.WrapWithXCode(err, ecode.ErrorSavedData)
	}

	return toEntity(stored), nil
}

// toEntity 视图模型 → 响应实体。
func toEntity(m *model.VWUser) *Entity {
	e := &Entity{
		ID:           m.ID,
		CreatedTime:  m.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedTime:  m.UpdatedAt.Format("2006-01-02 15:04:05"),
		CheckedGenre: m.CheckedGenre,
		Account:      m.Account,
		Email:        m.Email,
		Nickname:     m.Nickname,
		Gender:       uint8(m.Gender),
		GenderText:   m.Gender.String(),
		AvatarURL:    m.ShowAvatarURL(),
		HasPassword:  m.HasPassword(),
		State:        m.State,
		StateText:    m.StateText(),
		LastLoginIP:  m.LastLoginIP,
		LastDriverNo: m.LastDriverNo,
		Genres:       m.Genres(),
	}
	if m.LastLoginAt != nil {
		e.LastLoginTime = m.LastLoginAt.Format("2006-01-02 15:04:05")
	}
	return e
}
