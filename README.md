# quick-server-template

领域模块化单体 monorepo 模板（Go 1.27 / Gin）：`modules/` 领域模块 + 三端口（user/admin/openapi）
+ cron + consumer + 一次性命令；模块经 [mooth](https://github.com/gomooth/mooth) 脚手架一键生成。

## Usage

```shell
# 一条命令初始化（推荐）：克隆 + git 重立 + 装自基线 + 配置拷贝 + 编译自检
mooth init server-api
cd server-api

# 也可在空目录内初始化（当前目录形态）
mkdir my-project && cd my-project && mooth init
```

init 后（remote 留白由你接入）：`docker compose up -d`（登录依赖 Redis）→
`make build && ./main`。命令细节见
[mooth 文档](https://github.com/gomooth/mooth/tree/main/docs)。

<details>
<summary>无 mooth / 离线时的手工备选</summary>

```shell
git clone --depth=1 -b main https://github.com/gomooth/quick-server-template.git server-api

cd server-api
rm -rf .git

git init
git checkout -b main
git remote add origin your_url
git add .
git commit -m "init"
git push -u origin main
```

手工形态没有装自基线记录（`.mooth/origin`）——首次 `mooth upgrade-template`
会走首跑对拍补建基线。
</details>

## 编译

```shell
make hooks               # 可选：启用本地闸（pre-commit 四步 + pre-push 格式门）
make fmt-check           # 格式门只检查（CI gate / pre-push / make gate 共用口径）
make gate                # 统一门：格式 → 全量静态检查 → 依赖授权 → 单测档；发版前必跑
make license-check       # 依赖授权闸（mooth license-check 钉版；白名单 .mooth/license-allowlist，文件可选）
make lint                # 静态检查（缺省增量：只分析相对 HEAD 有变更的包；LINT_BASE=<分支> 对比分支）
make lint-full           # golangci-lint 全量门禁（pre-commit/CI gate 同款；首次运行需编译）
make build               # 本地编译，产物 main
make build:linux         # Linux 发行版（upx 压缩，产物入 .dist）
```

## 启动

```shell
./main                                   # 全部形态（三端口 + cron + consumer）
./main -mode=user                        # 仅用户端端口 :8000
./main -mode=admin                       # 仅管理端端口 :8001（可仅内网部署）
./main -mode=openapi                     # 仅三方开放面 :8002
./main -mode=cronjob                     # 仅定时任务
./main -mode=consumer                    # 仅消息消费者
./main -mode=cmd -cmd.name=example-simple -cmd.args=key1:value1   # 一次性命令
```

## 登录与 Redis

登录（两端会话与刷新令牌）依赖 Redis：默认 example 配置关闭，登录会返回明确指引（守护测试：`TestStatefulStoresRedisDisabled`）。
最快路径——仓库自带开发 compose（仅 Redis，服务本体仍本地跑 sqlite）：

```shell
docker compose up -d      # 起伴生 Redis（127.0.0.1:6379，数据落命名卷）
# storage/config/config.toml 中 [data.redis] enabled = true
./main -mode=all          # :8001 管理端登录 admin（初始密码见 [app.admin]）
```

## 数据库

出厂 SQLite，开箱即用（仅开发联调）。生产可切 MySQL 5.7+ 或 PostgreSQL 18+，两者均经迁移入口在真实实例上实测（守护测试：`TestAutoMigratePostgreSQLTableAndComments`、`TestAutoMigrateAddsOnUpdateForMySQL`）。切换方式：`storage/config/config.toml` 的 `[[data.persistent.connects]]` 改 `type` 与 `dsn`（样例配置内有三段示例）。各方言的行为差异（如账号比较在 MySQL 缺省排序规则下不区分大小写、在 PostgreSQL 与 SQLite 上区分）见 `docs/deployment.md`「数据库方言」。

## 新增业务模块（脚手架）

```shell
# 独立工具仓 github.com/gomooth/mooth
mooth new-module order --faces user,admin,job
mooth add-face order --face consumer
mooth add-consumer order --topic order.created --engine kafka   # 非 redis 引擎自动连带启用接线
mooth add-producer order --topic order.created
mooth add-job order --name order.cleanup --spec "*/10 * * * *"
mooth add-cmd order --name order:export
mooth add-migration order --name <说明> [--model <Struct>]   # 具名版本化迁移（序号自动续）
```

从 clone 到第一个业务闭环的完整旅程（决策流与各步详解）见 [docs/module-creation.md](docs/module-creation.md)。

生成整棵 `modules/order/` 子树并重生成 `modules/modules.go` 装配清单——不改任何手写文件。
模块内追加（消费者/生产者/任务/命令/迁移）按 topic/任务/命令/迁移粒度落既有模块，`--engine`
非 redis 时自动连带启用引擎接线（go get + engines.go 注册块 + tidy + 配置段）（未守护——mooth 仓域行为，守护面只对拍本仓测试树）。
架构红线（import 白名单）由 `internal/archtest` 守护测试在 CI 强制（守护测试：`TestPlatformNoModuleImport`、`TestCrossModuleOnlyFacade`、`TestBusinessNoFaceImport`）。

**所需 mooth 版本**：本模板的模块结构版本为 `TEMPLATE_LAYOUT_V6`（权威源：仓根
`.mooth/layout` 机器可读标记，配套
[mooth](https://github.com/gomooth/mooth) `TEMPLATE_LAYOUT_V6`）。mooth 每条生成
命令执行前自动对拍该标记——版本漂移会在**第一秒硬报错**并给出重装指令，无需人工
比对，也不必等守护测试红才发现（未守护——mooth 仓域行为）；`mooth doctor` 可随时一键体检（版本配套 / config
完整性 / 引擎接线 / 编译）。模板结构升级时两仓同步发版（改 `.mooth/layout` 一行即
配套发布纪律的物化）。

## AI 辅助开发（随仓出厂）

仓库自带三套 AI 约定资产，clone 即得：

- `.claude/rules/` —— 编码约定（分层聚合 / 命名 / 错误码与词条 / 测试分档等），编辑匹配路径的代码时自动注入上下文（工具行为本体未守护；规则文件的 frontmatter 合法性与路径匹配（守护测试：`TestRulesFrontmatterValid`、`TestRulesPathMatch`））；其他工具用户可直接阅读作约定参考
- `.claude/CLAUDE.md` —— 平台说明（运行形态、mooth 命令、架构树），随模板升级更新；根 `CLAUDE.md` 与 `.claude/rules/project/` 归项目自己的说明与约定，升级永不触碰
- `.claude/skills/mooth/` —— mooth 脚手架全量用法（命令族、生成后收尾、验证闭环）

Claude Code 使用者开箱即得上述注入；mooth 命令细节见 [mooth 文档](https://github.com/gomooth/mooth/tree/main/docs)。
