package ecode

import (
	"net/http"
	"testing"

	"github.com/gomooth/xerror/xcode"

	"github.com/stretchr/testify/assert"
)

// TestHTTPStatusMapping 模块错误码 HTTP 出口语义表（mq-metrics 收敛线
// Task 11，1xxx OpenAPI 段）：签名/参数/权限类客户端语义错误按语义出
// 4xx（含 403/405 特例），系统内部错误（1001）维持 500。
func TestHTTPStatusMapping(t *testing.T) {
	cases := []struct {
		name string
		got  xcode.XCode
		want int
	}{
		{"1001 InternalError", InternalError, http.StatusInternalServerError},
		{"1002 RequestParamError", RequestParamError, http.StatusBadRequest},
		{"1003 OpenAPIClosed", OpenAPIClosed, http.StatusForbidden},
		{"1004 RequestExpired", RequestExpired, http.StatusUnauthorized},
		{"1005 MethodNotAllow", MethodNotAllow, http.StatusMethodNotAllowed},
		{"1006 MissRequired", MissRequired, http.StatusBadRequest},
		{"1007 RequiredParamError", RequiredParamError, http.StatusBadRequest},
		{"1008 SignError", SignError, http.StatusUnauthorized},
		{"1009 BusinessError", BusinessError, http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, c.got.HttpStatus(),
				"%s 的 HTTP 出口应为 %d", c.name, c.want)
		})
	}
}
