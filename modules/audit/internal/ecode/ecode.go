// Package ecode audit 模块私有错误码（ ，号段 7xxx）。
// 通用 3xxx/4xxx 见 shared/ecode；本模块码从 700001 起递增。
package ecode

import "github.com/gomooth/xerror/xcode"

// NOTE: 模块业务错误码（7xxx 段，文案登记进模块 langs/）
var AuditInternalError = xcode.NewWithMessage(700001, "audit 模块内部错误")
