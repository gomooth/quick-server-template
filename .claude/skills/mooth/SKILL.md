---
name: mooth
description: 何时使用：要用 mooth 脚手架在本仓生成代码——新建领域模块（new-module）、给既有模块补面（add-face）、面内生成业务域 API（gen-api）、从 SQL 生成数据层五件套（gen-repo）。触发词：脚手架、代码生成、新模块、加面/补面、生成 API、生成 dao/model、mooth。
---

# mooth 脚手架使用

mooth 是本模板配套的代码生成 CLI（独立仓 gomooth/mooth；版本由 Makefile `MOOTH_VERSION` 锁定，与模板 `TEMPLATE_LAYOUT_V1` 配套）。本技能回答：选哪条命令、怎么调、生成后必做什么、怎么验证。参数与行为细节按命令读 `references/`。

## 决策流

| 需求 | 命令 |
|------|------|
| 新领域（新模块树） | `mooth new-module <n> --faces user,admin` |
| 既有模块加面 | `mooth add-face <n> --face consumer` |
| 面内加业务域（增删改查 API） | `mooth gen-api -c user -m <m> -d <d> -e all` |
| 有表结构 SQL，要 model/dao/filter/attr/cache | `mooth gen-repo -m <m> -d platform -s <f> -t <t>` |
| 改既有业务逻辑 | **不用 mooth**——直接编辑模块代码 |

注：新模块的登录态守卫不可直接复用 account 的 JWT/角色中间件（跨模块 import 对方 internal 被 archtest R2 禁止）；先挂 RESTFul 版本中间件即可编译可用，需要登录态时扩展 account facade。

## 调用形态

mooth 是标准 CLI，经 go 安装命令装好后直接调用（本技能对安装渠道中立，不绑定 `go run` 等代码渠道）：

```bash
go install github.com/gomooth/mooth@latest   # mooth --version 应输出 TEMPLATE_LAYOUT_V1（与模板配套；漂移处置见排障）
mooth gen-api -c user -m order -d product -e all
```

仓内另有 make 薄包装可选（版本经 Makefile `MOOTH_VERSION` 锁定；gen-api/gen-repo 的必填变量缺失时报错）：

| 目标 | 必填 | 可选 |
|------|------|------|
| `make new-module` | `name` | `faces`（缺省 user） |
| `make add-face` | `name`、`face` | — |
| `make gen-api` | `module`、`client` | `domain`（缺省与模块同名）、`endpoint`（缺省 all） |
| `make gen-repo` | `module`、`db`、`sql`、`tables` | `cache=1`、`overwrite=1` |

**必须传全参数**：mooth 缺参数会进 survey 交互式询问，AI 会挂死。make 的 gen-api/gen-repo 已加必填报错守卫；new-module/add-face 未加守卫（缺 `name` 仍会进交互）——四个目标都必须传全参数。

## 生成后收尾（漏了 = 静默不生效）

1. **gen-api 后两件必做**：`gofmt -w` 生成物（gen-api 产物未经 gofmt）；面包 `main.go` 的 NOTE 锚处调用 `register<Domain>(g)`
2. **gen-repo 后一件必做**：`modules/<m>/migrate.go` 的 `tables` 登记新模型（解开 model import 注释）
3. new-module / add-face：无必做手工步骤

细节与代码示例见对应 reference。

## 验证闭环

```bash
go build ./... && go test ./internal/archtest/
```

- archtest 是两仓版本漂移红线——生成物过不了，先怀疑 mooth 版本
- ecode 号段报错 → 补 `modules/<m>/README.md` 的 `ecode: Nxxx` 声明，或显式 `--ecode-start` 空段

## 本地联调（例外路径）

兄弟仓 `../mooth` 存在（两仓同步开发）时，可构建本地二进制直跑，不经模块代理解析：

```bash
go build -C ../mooth -o mooth . && ../mooth/mooth gen-api -c user -m order -d product -e all
```

## 排障

- mooth 下载/运行报 sumdb 404（goproxy.cn 镜像对新伪版本传播延迟）→ `GONOSUMDB=github.com/gomooth` 前缀重试，属瞬态
- 子命令不存在 / 生成物 archtest 红 → mooth 与模板版本漂移：`mooth --version` 核对 TEMPLATE_LAYOUT_V1 配套；需锁版本时走 make（Makefile `MOOTH_VERSION`）
- 生成代码「不生效」→ 先查收尾清单（路由挂载、迁移登记）

## references（按需读）

| 文件 | 场景 |
|------|------|
| `references/new-module.md` | 模块解剖、ecode 号段规则 |
| `references/add-face.md` | 补面行为与报错 |
| `references/gen-api.md` | 参数、生成物、gofmt+挂载两步、JWT 边界 |
| `references/gen-repo.md` | 参数、五件套行为、迁移登记、attr 精修 |
