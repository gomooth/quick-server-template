---
paths:
  - "/modules/**"
---

# 定时任务与命令约定

## Handler 组织

在模块内实现任务函数，经模块 `Register()`（`modules/<模块>/example.go` 形态）
登记进 registry——**不存在全局注册文件**。

快速路径：`mooth add-job <模块> --name <模块.动作> --spec "<cron>"` /
`mooth add-cmd <模块> --name <模块:动作>`——生成 `internal/core/<name_snake>.go`
任务/命令体函数（Run<Pascal> 骨架）与 Register 登记（插对应 NOTE 锚之前），
幂等语义与全量用法见 `.claude/skills/mooth/`：

```go
// modules/example/example.go
func Register() {
    registry.RegisterJob(registry.Job{
        Name: "example.simple",
        Spec: "*/10 * * * *",
        Run:  RunExample,
    })
    registry.RegisterCommand(registry.Command{
        Name: "example-simple",
        Run: func(ctx context.Context, args map[string]string) error { ... },
    })
}
```

## 开发约定

- 必须实现 `job.ICommandJob` 接口
  - 方法签名：`Run(args ...string) error`
- 定时任务/命令在**模块 Register()** 中经 `registry.RegisterJob/RegisterCommand` 登记，新代码加在 `// NOTE:` 之后。
- 需要防并发的定时任务必须使用 `global.Locker()` 加锁：
  - 锁键名格式：`jobTask:{业务域}:{动作}`
  - 获取锁失败时 `return nil`（跳过），不是返回错误
  - 用 `defer` 确保释放锁
- 在定时任务内部用 `context.Background()` 创建上下文

## 命令约定

- 命名规则：`:` 分隔业务域和动作（`lang:reload`），简单命令 `-` 分隔（`example-simple`）。
- 命令参数以 `map[string]string` 传入（`-cmd.args=key:value` 由 bootstrap 统一解析）；需要别名时在 Run 内自行取 `args["ver"]`/`args["version"]`。
