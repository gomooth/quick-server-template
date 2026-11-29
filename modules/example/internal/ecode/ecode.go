// Package ecode example 模块私有错误码（ ，号段 6xxx）。
// 通用 3xxx/4xxx 见 shared/ecode；本模块码从 600001 起递增。
package ecode

import "github.com/gomooth/xerror/xcode"

// NOTE: 模块业务错误码（6xxx 段，文案登记进模块 langs/）
var ExampleInternalError = xcode.NewWithMessage(600001, "示例模块文案")
