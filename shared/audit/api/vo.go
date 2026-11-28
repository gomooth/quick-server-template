// Package api 审计日志查询面（production-ready item 8）：GET /audits 分页查询，
// 由 account 模块代挂进管理端受保护组（health 同构；spec §9.9 装配清单）。
// 审计表为平台 store（internal/store/auditstore），无模块归属——查询面落
// shared（跨领域横切），直读平台 store。
package api

import "time"

// Item 审计日志查询行。
type Item struct {
	ID         uint      `json:"id"`
	Port       string    `json:"port"`
	UserID     uint      `json:"userId"`
	Account    string    `json:"account"`
	Role       string    `json:"role"`
	Method     string    `json:"method"`
	Route      string    `json:"route"`
	Status     int       `json:"status"`
	LatencyMs  int64     `json:"latencyMs"`
	IP         string    `json:"ip"`
	UA         string    `json:"ua"`
	TraceID    string    `json:"traceId"`
	BodyDigest string    `json:"bodyDigest"`
	CreatedAt  time.Time `json:"createdAt"`
}

// ListResponse 分页列表响应（Total + 当前页 Items）。
type ListResponse struct {
	Total int64  `json:"total"`
	Items []Item `json:"items"`
}
