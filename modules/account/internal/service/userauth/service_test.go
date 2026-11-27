package userauth

import (
	"context"
	"log"
	"os"
	"testing"

	"server-api/internal/global"
	"server-api/modules/account/internal/attr"
	"server-api/modules/account/internal/dao"
	"server-api/modules/account/internal/model"
	"server-api/testhelper"

	"github.com/gin-gonic/gin"
	"net/http/httptest"

	"github.com/gomooth/utils/userutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if err := testhelper.SetupTestWithDB(); err != nil {
		log.Printf("skip userauth tests: db unavailable: %v", err)
		os.Exit(0)
	}
	code := m.Run()
	testhelper.Cleanup()
	os.Exit(code)
}

// TestLoginSuccessAndWrongPassword 登录服务行为测试（终审 Important #2：
// service 层此前零测试）。建用户 → 正确密码登录成功 → 错误密码返回认证错误。
func TestLoginSuccessAndWrongPassword(t *testing.T) {
	ctx := context.Background()
	accountName := "userauth-login-test@t.com"

	db, _ := global.Database().Get("platform")
	cleanup := func() {
		var ids []uint
		db.Unscoped().Model(&model.User{}).Where("account = ?", accountName).Pluck("id", &ids)
		if len(ids) > 0 {
			db.Unscoped().Where("user_id IN ?", ids).Delete(&model.UserRole{})
			db.Unscoped().Where("id IN ?", ids).Delete(&model.User{})
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	pwdHash, err := userutil.Sum("right-pass-123")
	require.NoError(t, err)

	record := &model.User{
		Account:  accountName,
		Nickname: "登录测试",
		Password: pwdHash,
		State:    1,
	}
	stat := &model.UserStat{FromPlatformID: attr.UserFromPlatformAccount}
	genres := []int8{int8(attr.RoleUser)}
	require.NoError(t, dao.NewUser().Create(ctx, genres, record, stat))

	svc := new(Service)

	// 登录服务依赖请求级 gin 上下文（解析 App 头构建 token 元数据）
	newGinCtx := func() *gin.Context {
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		gtx, _ := gin.CreateTestContext(w)
		gtx.Request = httptest.NewRequest("POST", "/user/auth/tokens", nil)
		gtx.Request.Header.Set("X-Language", "zh-CN")
		return gtx
	}

	// 正确密码 → 登录成功，返回 token 实体
	tok, err := svc.Login(newGinCtx(), &CreateTokenRequest{
		Account:  accountName,
		Password: "right-pass-123",
	})
	require.NoError(t, err)
	require.NotNil(t, tok)
	assert.NotEmpty(t, tok.AccessToken)

	// 错误密码 → 认证错误（ecode 4000 语义）
	_, err = svc.Login(newGinCtx(), &CreateTokenRequest{
		Account:  accountName,
		Password: "wrong-pass",
	})
	assert.Error(t, err, "错误密码应返回认证错误")
}
