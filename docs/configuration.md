# 配置说明

配置字段清单及注释见 `storage/config/config.example.toml`（不存在时会自动复制为 `config.toml`）。本文只记录 toml 表达不出的行为特性。

## 端口与形态

| 段 | 端口 | 鉴权 | 说明 |
|----|------|------|------|
| `[server.user]` | :8000 | JWT + 角色 | 用户端（登录用户） |
| `[server.admin]` | :8001 | JWT + 角色（独立） | 管理端；`[server.admin].session.db` 默认 11 |
| `[server.openapi]` | :8002 | AppID + 签名 | 三方开放面 |

- 用户端/管理端为独立引擎：各自 addr/host/cache/session，可分进程部署（`-mode=user|admin`）。
- 会话键空间按端口隔离（Redis DB user=10/admin=11）：同一用户两端登录互不顶号、注销不连坐。

## 模块私有段

```toml
[modules.account]
db_connect = "platform"   # 模块使用的数据库连接名（默认 platform）
```

## 消费引擎

`[consumer].engine`：`redis`（默认）/ `kafka` / `httpsqs` / `rabbitmq`——由 queuer 运行器读取，
非法值启动报错不静默空转。

引擎构造经 `internal/server/queuer/engines.go` 注册表（平台唯一 wiring 点）。**所选
引擎的连接地址未配置时启动即报错**（如 engine=redis 而 `[consumer.redis].addr` 为
空——含「未登记任何该引擎消费者」的裸裁剪部署；此前静默跳过的行为已改为显式报错）。
不用某引擎的克隆者裁剪方式见 `.claude/rules/consumer.md`「引擎裁剪」。

## pprof 调试服务

`[app].pprof_enabled`（默认 false）+ `[app].pprof_addr`（默认 127.0.0.1:6060）：
开启后本机可访问 `/debug/pprof/`，含 Go 1.27 的 `goroutineleak`
（永久阻塞 goroutine 检测）等运行期诊断端点。

## 链路追踪

`[app.trace]`（装配见 `internal/telemetry`；字段注释另见 `config.example.toml`）：

| 键 | 默认 | 语义 |
|---|---|---|
| `enabled` | `false` | 总开关：关闭 = 全局 noop（provider/propagator），零开销 |
| `otlp_endpoint` | `""` | OTLP collector 地址（`host:port`，`http://`/`https://` 前缀自动剥离）；`http://`（或无前缀）走明文（TLS 终结交由反代/collector 前置），`https://` 走 TLS（自签证书需系统信任或反代终结）；**空 = 不上报**，span 仍 recording，`trace_id`/`span_id` 仅进本地日志关联 |
| `sample_ratio` | 缺省 `0.0`（= 全丢弃），手写段必须显式设置；推荐 `1.0` | 采样率 0.0~1.0（越界收敛：0=全丢弃、1=全采样）；采样器为 `ParentBased + TraceIDRatioBased`——带远端父链的请求跟随父决策，本地根按比例 |
| `db_span` | `false` | GORM SQL span（`db <op>`，属性含 db.system/rows/elapsed） |
| `redis_span` | `false` | go-redis 命令 span（`redis <cmd>`） |

> **注意**：`[app.trace]` 段为手写新增时（存量部署升级场景），`sample_ratio` 缺省取 Go 零值 `0.0` 即全采样丢弃——`enabled=true` 后日志仍无 `trace_id` 多属此因，需显式配置 `sample_ratio=1.0`。`config.example.toml` 已显式写 `1.0`，照抄示例段则无此陷阱。

- **本段不支持热重载，改动需重启**：TracerProvider 采样器在装配期固化、运行期不可切换（enabled/采样率/endpoint 的增改都走重启）；`watch_config_enabled` 的整体替换对 trace 段无效（与 DB/Redis 连接同一口径，见「三个清理/监听开关的交互」）。
- 采样决策独立于上报：`otlp_endpoint` 为空时 span 照常 recording 并进日志/传播，仅不上报——本地关联（日志按 trace_id 聚合）不依赖 collector。
- 开启后：HTTP 端口入站提取 `traceparent`、响应头回写供调用方/网关串联；链内 `slog.*Context` 日志自动带 `trace_id`/`span_id`；MQ 生产按引擎口径传播（口径与陷阱见 `docs/notes.md`）；OTLP 不可达不阻塞启动（见 `docs/notes.md`）。

## 多源配置

- **本地文件**：`storage/config/config.toml`
- **远程 URL**：`./main -conf=https://www.domain.com/app/config.toml`
- **自动复制**：`config.toml` 不存在时从 `config.example.toml` 自动复制

## 环境变量覆盖

优先级：环境变量 > 配置文件 > 默认值。

```bash
export TEST_CONFIG_PATH=/path/to/config.toml   # 指定配置文件路径（测试）
export APP_ENV=prod                             # 设置应用环境
```

## 三个清理/监听开关的交互

| 开关 | 作用 | 交互 |
|------|------|------|
| `app.clear_example_file` | 删除 `config.example.toml` | 独立生效 |
| `app.clear_config_file` | 删除 `config.toml` | 若同时开启 `watch_config_enabled` 则跳过删除 |
| `app.watch_config_enabled` | 监听配置**目录**（原子保存换 inode 不失效），热重载 | 热重载为原子整体替换（`config.Swap`），DB/Redis 连接等仍需重启 |

## 配置验证

```bash
./main -conf=config.toml -mode=user
```
