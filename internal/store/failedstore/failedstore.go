// Package failedstore 失败任务/失败消费记录的落库设施（spec §14：平台层职责）。
//
// 设计要点（对应 shared 层纯度要求）：
//   - gorm 模型不导出：持久化技术封死在本包，不向任何上层泄漏类型
//   - 收 *gorm.DB 参数而非自取连接：避免「本包 → global → database →
//     database/internal（迁移）→ 本包」的 import 环
//   - 迁移与写入共用同一份模型定义（MigrateModels），消除双份定义漂移
//   - 未来失败记录若成为管理功能（查询/补偿），模块可直接 import 本包读取
package failedstore

import (
	"context"

	"gorm.io/gorm"
)

// JobFailure 定时任务失败记录（纯数据，无持久化依赖）。
type JobFailure struct {
	Name    string // 任务名
	Args    string // 参数（JSON）
	Payload string // 错误载荷（JSON）
	Errors  string // 错误堆栈
}

// ListenerFailure 消息消费失败记录（纯数据，无持久化依赖）。
type ListenerFailure struct {
	Group   string // consumer group
	Topic   string // 主题
	Msg     string // 原始消息
	Payload string // 错误载荷（JSON）
	Reason  string // 错误堆栈
}

// failedJob / failedListener gorm 模型（不导出：表 failed_jobs / failed_listeners）。
type failedJob struct {
	gorm.Model

	JobName     string
	JobArgs     string
	Payload     string
	Errors      string
	Handled     bool
	HandledAt   *int64
	Compensated bool
}

type failedListener struct {
	gorm.Model

	ConsumeGroup  string
	Topic         string
	Msg           string
	FailedPayload string
	FailedReason  string
}

// MigrateModels 返回迁移注册用的模型（供 internal/database 的 AutoMigrate）。
func MigrateModels() []any {
	return []any{&failedJob{}, &failedListener{}}
}

// MigrateTables 返回「模型 → 表说明」对（供迁移表注释注册）。
func MigrateTables() map[any]string {
	return map[any]string{
		&failedJob{}:      "失败系统任务记录",
		&failedListener{}: "失败消息消费记录",
	}
}

// SaveJobFailure 写入失败任务记录。
func SaveJobFailure(ctx context.Context, db *gorm.DB, in JobFailure) error {
	if db == nil {
		return nil
	}
	return db.WithContext(ctx).Create(&failedJob{
		JobName: in.Name,
		JobArgs: in.Args,
		Payload: in.Payload,
		Errors:  in.Errors,
	}).Error
}

// SaveListenerFailure 写入失败消费记录。
func SaveListenerFailure(ctx context.Context, db *gorm.DB, in ListenerFailure) error {
	if db == nil {
		return nil
	}
	return db.WithContext(ctx).Create(&failedListener{
		ConsumeGroup:  in.Group,
		Topic:         in.Topic,
		Msg:           in.Msg,
		FailedPayload: in.Payload,
		FailedReason:  in.Reason,
	}).Error
}
