package ecode

import (
	"net/http"

	"github.com/gomooth/xerror/xcode"
)

var (
	InternalError      = xcode.NewWithMessage(1001, "系统内部错误")
	RequestParamError  = xcode.NewWithHTTPStatus(1002, http.StatusBadRequest, "请求参数错误")
	OpenAPIClosed      = xcode.NewWithHTTPStatus(1003, http.StatusForbidden, "未被授权访问")
	RequestExpired     = xcode.NewWithHTTPStatus(1004, http.StatusUnauthorized, "请求已过期")
	MethodNotAllow     = xcode.NewWithHTTPStatus(1005, http.StatusMethodNotAllowed, "请求方式不支持")
	MissRequired       = xcode.NewWithHTTPStatus(1006, http.StatusBadRequest, "必填参数未设置")
	RequiredParamError = xcode.NewWithHTTPStatus(1007, http.StatusBadRequest, "必填参数错误")
	SignError          = xcode.NewWithHTTPStatus(1008, http.StatusUnauthorized, "签名错误")
	BusinessError      = xcode.NewWithHTTPStatus(1009, http.StatusBadRequest, "业务系统错误")
)
