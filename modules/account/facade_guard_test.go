package account

import (
	"net/http/httptest"
	"testing"

	"server-api/modules/account/internal/attr"
	"server-api/modules/account/internal/helper"
	"server-api/modules/account/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// TestFacadeGuardFactories facade 鉴权组合件工厂出口（spec D1）：
// 四个出口经 facade 转发模块内组合单点，返回非空中间件链。
func TestFacadeGuardFactories(t *testing.T) {
	assert.NotEmpty(t, Facade.UserGuard())
	assert.NotEmpty(t, Facade.AdminGuard())
	assert.NotEmpty(t, Facade.OpenapiAuth())
	assert.NotEmpty(t, Facade.OpenapiAuthWithoutSign())
}

// TestFacadeParseOpenAPP 三方应用上下文解析剥密钥（spec D1：AppSecret
// 永不出模块——OpenAPPBrief 无 Secret 字段即编译期保证）。
func TestFacadeParseOpenAPP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set(helper.OpenAPPIDKey, &model.OpenAPP{
		AppID:     "app-1",
		AppSecret: "s3cret",
		State:     attr.OpenAPPStateNormal,
	})

	brief, err := Facade.ParseOpenAPP(c)
	assert.NoError(t, err)
	assert.Equal(t, "app-1", brief.AppID)
	// int8 值域（attr.OpenAPPState 含负值态 Forbidden=-2/Stopped=-1——
	// 终审 Minor #1：uint8 会把负半域回绕 254/255）
	assert.Equal(t, int8(attr.OpenAPPStateNormal), brief.State)
}

// TestFacadeParseOpenAPPMissing 未经鉴权链的上下文：返回零值不报错
// （对齐既有 helper.ParseOpenAPP 语义——无键=(nil, nil)）。
func TestFacadeParseOpenAPPMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	brief, err := Facade.ParseOpenAPP(c)
	assert.NoError(t, err)
	assert.Empty(t, brief.AppID)
}
