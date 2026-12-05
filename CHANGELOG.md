# Changelog

本文件记录模板仓对外可见的变更。使用者经 `mooth upgrade-template` 升级时，报告会引用此处条目。发版（tag）必附条目，破坏性变更显式标注。

## v0.3.0（2026-12-05）

### 新增

- 热重载边界告警：`watch_config_enabled` 重载后不可热生效段（端口/isolation/会话键空间/链路/基础设施连接等构造期定型段）变更时告警「需重启」（曾静默半新半旧）；边界清单见 `docs/configuration.md`「热重载边界」节
- 三方应用缓存失效命令 `openapp:reload`（`open_apps` 表直改后即刻生效，替代最长 1h 的 TTL 等待）
- 四处新架构守护：isolation 登记表三向对拍、面级件权重序、MQ 驱动 import 单点、模块禁 import 端口运行器
- user/admin 端口运行器形状测试（探针可达+面级件消费）

### 修复

- 启动期 debug 级配置全量输出退役（JWT secret/管理员密码/DSN 曾落日志文件）
- 任务重放（`failed:replay -cmd.args=target:jobs`）接入分布式锁与失败落库闭环（曾裸跑：与调度器并发可双跑、重放失败不落库）
- 管理端创建/修改用户放行纯普通用户角色（`genres: [0]` 曾被过滤导致不可建不可改）
- 刷新令牌轮换改「先建新后删旧」原子序（写新失败旧凭证保留可重试；曾先删后建失败即双失效强制重登）
- `facade.HasAnyRole` 未知角色名曾折叠为普通用户角色（fail-open）；同时修复其 DAO 查询 SQL 拼接缺陷（方法此前不可用）
- crontab 停机等待在跑任务收尾（10s 超时上限；曾硬杀且失败不落库）
- 模块级资源释放先于基础设施关闭（两级释放语义；曾与设施同链 LIFO 倒挂，依赖模块 Release 全空操作免疫）
- 审计敏感键掩码词族扩充（pwd/passphrase/privateKey/credential/accessKey 等别名曾明文进 BodyDigest）
- 管理端 Base64 上传图片统一 `.jpg` 扩展名（曾 `.png` 扩展名装 JPEG 字节）；非图片类型显式报错（曾返回未写入的 URL）
- 无签名链（`AuthWithoutSign`）不再强制 `Sign` 头（轻链与无签名语义矛盾）
- 会话链 user/admin 双份同构归一为面无关服务（后续修复单点生效）
- 其余：登录日志失败留痕、i18n 硬编码词条化、慢请求头超时防线、kafka 在线标记 TTL 与续期、trace 采样率缺省告警、lang 词条文件丢失告警、Dockerfile 版本变量注入等低档清偿

### 破坏性变更

- **`facade.HasAnyRole` 未知角色名改 fail-secure**（返回 false+告警）：跨模块消费方传自定义角色名（如市场 rbac 的细粒度角色）时判定语义反转，须改用已知角色集或经角色段守卫
- **任务重放并发语义收紧**：job 重放在锁占用（调度器在跑同名任务）时返回错误非静默跳过；依赖「重放恒 exit 0」的脚本需处理非零退出
- **无签名链放宽 `Sign` 头**：曾强制携带的轻链调用方可省略该头（行为放宽，存量调用方不受影响）
- **轮换并发语义收紧**：同 refresh token 并发轮换恰一胜出，败者 401 fail-secure 拒绝（不族吊销）；客户端重试即用胜者响应的新凭证

### 配套要求

- mooth ≥ v0.8.2（`regen-manifest` 生成清单使用模块级释放登记；旧版生成物编译兼容但语义回退，模板守护测试红灯即提示升级）

## v0.2.0（2026-12-05）

### 新增

- 开放面签名新增 `Nonce` 必填参数与重放拒绝（验签后查重；Redis 未启用退内存查重）
- 开放面幂等键（`Idempotency-Key`，同键同指纹（含查询串）窗口内回放首次响应；401 与瞬时 5xx 不入缓存；`[server.openapi].idempotency` 配置段，默认关）
- 登录限流 Redis 全局精确计数（多实例共享、键前缀分端口；未启用维持单实例内存计数）
- 出站 HTTP 客户端封装 `pkg/http/xclient`（链路注入/出站指标/错误日志/超时/重试预接线；TLS 选项：跳过校验与自定义受信 CA 池）
- 分布式 ID 生成器 `utils/idgen`（雪花算法；`[app].idgen_worker_id` 配置；上传文件名生成采用）

### 修复

- 限流组件遇 Redis 运行期故障改为放行并告警（原 500 连坐可用性）

### 移除

- 未实现的 `[data.elasticsearch]` 配置段（该段从未生效；toml 未知段默认忽略，存量配置文件零影响）

### 破坏性变更

- **开放面签名规范串新增 `nonce` 参数**：签名输出变化，存量签名调用方须在请求头携带 `Nonce` 并纳入签名计算（`apiVersion`/`signType` 不变）

## v0.1.0（2026-12-04）

首个版本纪元 tag（版本线起点，与家族库各自独立编号）。此前变更不回溯编目。

### 新增

- 模板平台升级通道：配套 mooth `upgrade-template` 命令（三方合并送达平台壳演化，本地修改受判脏闸保护；使用者升级指南见 `docs/upgrade-template.md`）
- 使用者升级文档 `docs/upgrade-template.md`

### 配套要求

- mooth ≥ 升级通道版本（`go install github.com/gomooth/mooth@latest`）
- 市场模块声明标记统一带后缀（`.mooth-module.toml`），配套市场仓 v0.6.2+
