# gen-api — 面内生成业务域

在既有模块的面内生成业务域代码（controller / service / request / response / 路由分组）。

## 命令形态

```bash
mooth gen-api -c user -m order -d product -e all
```

## 参数表

| 参数 | 缩写 | 必填 | 说明 |
|------|------|------|------|
| `--client` | `-c` | 是 | 面端口：`user`（userapi，:8000）/ `admin`（adminapi，:8001）/ `openapi`（openapi，:8002） |
| `--module` | `-m` | 是 | 目标模块树名（`modules/<m>`，须已由 new-module 创建） |
| `--domain` | `-d` | 否 | 业务域（缺省与模块同名；单模块单域起步） |
| `--endpoint` | `-e` | 否 | `all`（分页/创建/详情/修改/删除，默认）/ `read`（分页/详情）/ `write`（创建/修改/删除） |

## 行为要点

生成物（以 `client=user -m order -d product` 为例。命名规则：**面壳目录 = client 名加 `api` 后缀**（userapi/adminapi；openapi 例外，面壳目录就叫 `openapi`）；**能力包目录 = client 名**（`internal/service/user/`））：

```
modules/order/userapi/product/router.go        # 域路由分组（package product，导出 Register）
modules/order/userapi/product/controller.go    # 薄 controller：参数解析与响应封装
modules/order/internal/service/user/product/{service,request,response}.go
```

- 生成端点是骨架，**实现前端点返回的是空数据的成功响应而非报错**——request 的 Create/Modify `Validate()` 返回 not implement 且 controller 尚未接线调用；service 方法返回零值。真正的业务量在：request 字段与 `Validate()`、response entity、service 接 dao（参照 `modules/account/internal/service/admin/user/` 的 `dbquery.NewQuery` + `xcopy.Copy` 模式）
- **JWT/角色守卫目前无法跨模块复用**：`helper.UserStatefulStore()` / `attr.NewRole` 在 account 的 internal，archtest R2 禁止跨模块 import 对方 internal（facade 只导出角色常量与只读查询）。新模块先挂 RESTFul 版本中间件即可编译可用；要登录态需先扩展 account facade（独立设计决策，勿绕）

## 生成后收尾（两件必做）

1. **goimports**——gen-api 产物是 4 空格缩进、未经 gofmt（new-module/gen-repo 会自动格式化，gen-api 不会）。以 client=user、模块 order、域 product 为例（按上节命名规则代入实际值；admin → `adminapi`，openapi 面壳与能力包同名 `openapi`；含 import 排序；未安装先 `go install golang.org/x/tools/cmd/goimports@latest`）：

   ```bash
   goimports -w modules/order/userapi/product/ modules/order/internal/service/user/product/
   ```

2. **路由挂载**——域 `Register` 不自动注入，在面壳 `main.go` 的 NOTE 锚处 import + 调用：

   ```go
   // modules/order/userapi/main.go
   import "server-api/modules/order/userapi/product"

   g := router.Group("/order", middleware.RESTFul(global.ApiVersionLatest))
   product.Register(g)   // 最终路径 /order/products、/order/products/:id
   ```

   import 补 `server-api/internal/global` 与 `github.com/gomooth/pkg/http/middleware`；直接 `product.Register(router)` 则路径无模块前缀。openapi 面新域须自行挂鉴权（`mw.Auth()`，`mw = modules/<m>/internal/middleware/openapi`——account 的先例；该包 mooth 不生成、R2 又禁跨模块 import account，新模块须参照 account 的实现自建）。

验证：`go build ./... && go test ./internal/archtest/`

## 错误与注意

- 面端口不在白名单 → 报错并列合法值；非法标识符（大写/连字符/数字开头）→ 拒绝
- `modules/<m>` 不存在 → 拒绝，提示先 `mooth new-module`
- 缺参数会进 survey 交互式询问——AI 场景必须传全参数
