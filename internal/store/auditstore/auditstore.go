// Package auditstore 管理端操作审计日志的落库设施（spec §14：平台层职责，
// production-ready item 8）。模式逐条对照 failedstore：模型不导出、收 *gorm.DB
// 参数而非自取连接、迁移与写入共用同一份模型定义（MigrateModels）。
package auditstore

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// Entry 审计日志行（纯数据，无持久化依赖；internal/audit 的机制层以别名
// 复用本定义，查询面（shared/audit/api）经 ListAudits 读出）。
type Entry struct {
	ID         uint      // 行 ID（写入时忽略，查询时回填）
	Port       string    // 端口（admin）
	UserID     uint      // 操作者 ID（未认证请求为 0）
	Account    string    // 操作者账号（guard identity；登录端点回退 body account）
	Role       string    // 操作者角色
	Method     string    // HTTP 方法
	Route      string    // 路由模式（FullPath；未匹配时回退原始路径）
	Status     int       // 响应状态码
	LatencyMs  int64     // 处理耗时（毫秒）
	IP         string    // 客户端 IP
	UA         string    // User-Agent
	TraceID    string    // 链路追踪 ID（trace 关=全零串）
	BodyDigest string    // 请求参数脱敏快照（≤512 字节）
	CreatedAt  time.Time // 写入时间（查询时回填）
}

// Filter 审计查询过滤（零值=不筛选；时间为闭区间边界，指针 nil=不限）。
type Filter struct {
	UserID uint
	Route  string
	Start  *time.Time
	End    *time.Time
}

// auditLog gorm 模型（不导出：表 audit_logs）。显式声明 ID/CreatedAt/UpdatedAt/
// DeletedAt 四字段而非嵌 gorm.Model——CreatedAt 才能单独打索引（时间范围查询）；
// 索引一律 gorm 自动命名（sqlite 索引名为库级全局，禁显式命名）。
type auditLog struct {
	ID         uint `gorm:"primaryKey"`
	Port       string
	UserID     uint `gorm:"index"`
	Account    string
	Role       string
	Method     string
	Route      string `gorm:"size:191;index"`
	Status     int
	LatencyMs  int64
	IP         string
	UA         string `gorm:"size:256"`
	TraceID    string
	BodyDigest string    `gorm:"size:512"`
	CreatedAt  time.Time `gorm:"index"`
	UpdatedAt  time.Time
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

// MigrateModels 返回迁移注册用的模型（供 internal/database 的 AutoMigrate）。
func MigrateModels() []any {
	return []any{&auditLog{}}
}

// MigrateTables 返回「模型 → 表说明」对（供迁移表注释注册）。
func MigrateTables() map[any]string {
	return map[any]string{
		&auditLog{}: "管理端操作审计日志",
	}
}

// SaveAudits 批量写入审计日志（异步 writer 攒批后调用；db==nil 静默返回 nil）。
func SaveAudits(ctx context.Context, db *gorm.DB, entries []Entry) error {
	if db == nil || len(entries) == 0 {
		return nil
	}

	rows := make([]auditLog, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, auditLog{
			Port:       e.Port,
			UserID:     e.UserID,
			Account:    e.Account,
			Role:       e.Role,
			Method:     e.Method,
			Route:      e.Route,
			Status:     e.Status,
			LatencyMs:  e.LatencyMs,
			IP:         e.IP,
			UA:         e.UA,
			TraceID:    e.TraceID,
			BodyDigest: e.BodyDigest,
		})
	}
	return db.WithContext(ctx).Create(&rows).Error
}

// ListAudits 分页列出审计日志（ID 倒序：最新在前；软删除行自动排除；
// db==nil 返回空结果）。
func ListAudits(ctx context.Context, db *gorm.DB, filter Filter, offset, limit int) ([]Entry, int64, error) {
	if db == nil {
		return nil, 0, nil
	}

	build := func(q *gorm.DB) *gorm.DB {
		q = q.Model(&auditLog{})
		if filter.UserID > 0 {
			q = q.Where("user_id = ?", filter.UserID)
		}
		if len(filter.Route) > 0 {
			q = q.Where("route = ?", filter.Route)
		}
		if filter.Start != nil {
			q = q.Where("created_at >= ?", *filter.Start)
		}
		if filter.End != nil {
			q = q.Where("created_at <= ?", *filter.End)
		}
		return q
	}

	var total int64
	if err := build(db.WithContext(ctx)).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []auditLog
	if err := build(db.WithContext(ctx)).
		Order("id DESC").
		Offset(offset).Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	entries := make([]Entry, 0, len(rows))
	for _, r := range rows {
		entries = append(entries, Entry{
			ID:         r.ID,
			Port:       r.Port,
			UserID:     r.UserID,
			Account:    r.Account,
			Role:       r.Role,
			Method:     r.Method,
			Route:      r.Route,
			Status:     r.Status,
			LatencyMs:  r.LatencyMs,
			IP:         r.IP,
			UA:         r.UA,
			TraceID:    r.TraceID,
			BodyDigest: r.BodyDigest,
			CreatedAt:  r.CreatedAt,
		})
	}
	return entries, total, nil
}
