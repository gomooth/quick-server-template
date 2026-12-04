# Changelog

本文件记录模板仓对外可见的变更。使用者经 `mooth upgrade-template` 升级时，报告会引用此处条目。发版（tag）必附条目，破坏性变更显式标注。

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
