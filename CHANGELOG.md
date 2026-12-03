# Changelog

本文件记录模板仓对外可见的变更。使用者经 `mooth upgrade-template` 升级时，报告会引用此处条目。发版（tag）必附条目，破坏性变更显式标注。

## v0.1.0（2026-12-04）

首个版本纪元 tag（版本线起点，与家族库各自独立编号）。此前变更不回溯编目。

### 新增

- 模板平台升级通道：配套 mooth `upgrade-template` 命令（三方合并送达平台壳演化，本地修改受判脏闸保护；使用者升级指南见 `docs/upgrade-template.md`）
- 使用者升级文档 `docs/upgrade-template.md`

### 配套要求

- mooth ≥ 升级通道版本（`go install github.com/gomooth/mooth@latest`）
- 市场模块声明标记统一带后缀（`.mooth-module.toml`），配套市场仓 v0.6.2+
