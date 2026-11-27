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

`[consumer].engine`：`redis`（默认）/ `kafka` / `httpsqs`——由 queuer 运行器读取，
非法值启动报错不静默空转。

## pprof 调试服务

`[app].pprof_enabled`（默认 false）+ `[app].pprof_addr`（默认 127.0.0.1:6060）：
开启后本机可访问 `/debug/pprof/`，含 Go 1.27 的 `goroutineleak`
（永久阻塞 goroutine 检测）等运行期诊断端点。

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
