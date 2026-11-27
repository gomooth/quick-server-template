# 注意事项

> 通用组件访问方式与禁用行为见 `docs/architecture.md`「全局组件访问」；Session 存储降级见 `rules/jwt.md`；健康检查端点见 `docs/deployment.md`。本文仅列项目特有的陷阱与警告。

## 安全警告

- **JWT 密钥**：`app.secret` 必须改为强随机字符串，不要用默认值 `go-quick-server-template`
- **示例文件**：生产环境设置 `app.clear_example_file=true` 清理示例代码
- **角色名称**：超级管理员角色为 `RoleSuper`（非 RoleAdmin）
- **OpenAPI 签名**：`appSecret` 存于 `open_apps` 表不可泄露；`sign-debugger` AppID 仅用于调试，生产环境确保不存在此记录；签名算法不加密传输内容，生产必须走 HTTPS

## 常见陷阱

- **Cache 禁用但代码使用**：DAO/Service 调用 `global.StringCacheManager()` 前未检查错误，导致运行时 panic
- **SessionStoreClient 为 nil**：Redis 未启用时用 JWT 有状态中间件会空指针（自动降级为内存存储，重启后 Session 丢失）
- **模式别名**：`cron`/`job`/`cronjob` 等效；`cmd`/`command` 等效
- **配置文件删除**：`clear_config_file=true` 会删除本地配置文件，Docker 挂载卷时需注意
- **热重载**：watch 配置目录，配置原子整体替换（并发安全）；DB/Redis 连接与 `[app.trace]`（采样器运行期不可切换）仍需重启生效
- **OTLP 不可达**：`otlp_endpoint` 配了但 collector 连不上——不 crash、不阻塞启动（批量导出异步重试）；错误经 otel ErrorHandler 收敛进 slog（`otel error` 行），排障先查 collector 可达性与 endpoint（`host:port`，`http://`/`https://` 前缀自动剥离）
- **MQ 链路传播口径**：kafka 经消息 header 双向传播（不改消息体）；redis/httpsqs 仅对 **JSON 消息**生效——traceparent 等字段内嵌进 JSON payload，注入会向 payload **追加字段**（异构消费方需知晓解析时忽略未知字段）；业务代码向引擎 API 传 ctx 即自动传播（生产注入/消费提取），无需手工传字段

## 性能提醒

- 数据库连接池 `max_idle=10`、`max_open=100` 为默认值，高负载场景需要调整
- 避免 N+1 查询，使用 GORM Preload
- 热点数据用模块 `internal/cache` 层缓存，设置合理过期时间（默认 15 分钟，防止缓存永存）
- Job 防并发用 `global.Locker()`（不变），锁键名格式 `jobTask:{业务域}:{动作}`
- OpenAPI 限流中间件 `IPRateLimit()` 按请求频率限制，保护后端

## 扩展点

- **新增数据库连接**：在 `data.persistent.connects` 加配置 → 在 `modules/<模块>/internal/` 下建 model/dao/cache/filter/attr 子目录→ `global.Database().Get("连接名")` 取连接
- **新增缓存/锁引擎**：配置引擎 → 在平台层实现适配器（锁现于 `internal/global/internal/locker`）

## 出站 HTTP 传播

服务间 HTTP 调用应把当前链路注入 `traceparent` 请求头（W3C TraceContext），下游服务即可接续同一链路。入站提取与响应头回写由 HTTP 端口中间件自动完成（见 `docs/configuration.md`「链路追踪」），**出站需业务代码自理**：统一走 `internal/telemetry.InjectTraceHeader(ctx, h)`——当前 ctx 无有效 span 时不注入（no-op），trace 关闭时同理零副作用。

标准库直用：

```go
req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
if err != nil {
    return err
}
telemetry.InjectTraceHeader(ctx, req.Header)
```

resty 客户端统一接线（钩子对所有请求生效；resty v2 为 `OnBeforeRequest`，v3 同功能钩子为 `OnRequest`）：

```go
client.OnBeforeRequest(func(c *resty.Client, r *resty.Request) error {
    telemetry.InjectTraceHeader(r.Context(), r.Header)
    return nil
})
```
