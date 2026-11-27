# MQ 引擎（五仓家族）

## 引擎矩阵

| 引擎 | 消费 | 生产 | 驱动仓 | 备注 |
|---|---|---|---|---|
| redis | ✅（默认 `[consumer].engine`） | ✅ | `github.com/gomooth/mq-redis` | 键名 `queue:<topic>` |
| kafka | ✅ | ✅ | `github.com/gomooth/mq-kafka` | group 经 `Group` 字段；重试队列落 redis |
| httpsqs | ✅ | ✅ | `github.com/gomooth/mq-httpsqs` | |
| rabbitmq | ✅ | ✅ | `github.com/gomooth/mq-rabbit` | v1 语义见下 |

统一接口与共享内核在根仓 `github.com/gomooth/mq`（接口 re-export 面 + types/
retry/metrics/trace 等公开内核包——公共契约，变更需根仓发版）。

## 装配与裁剪

- **消费引擎**由 `[consumer].engine` 决定（redis 默认），引擎名非法或地址未配置
  启动报错不静默空转；
- **生产引擎**由 `[producer].engine` 显式必填（无缺省——未配置即报错，防存量
  kafka 部署静默切引擎）；
- 引擎 wiring 全仓唯一集中地：`internal/server/queuer/engines.go`（消费与生产
  的注册表都在此）。**不用某引擎的克隆者：删 engines.go 对应注册块 +
  `go mod tidy`**，该驱动仓及其独占依赖（如 sarama 一族）整个从构建与
  go.mod 消失；
- 失败落库（failed_listener）四引擎统一注入（平台 failedstore），模块消费
  失败可查可重放（见下「失败闭环」）。

## rabbitmq v1 语义

- 寻址：`dest` = queue 名，经默认交换机（direct 语义，declare 即隐式绑定
  routing key=queue 名）；自定义交换机经 `[consumer].rabbitmq.exchange` /
  `[producer].rabbitmq.exchange`；
- 重试：仅 `RetryModeSync`（handler 内重试）；`RetryModeRequeue` 显式不支持
  ——Nack(requeue) 立即重投（无延迟），与 kafka/redis 的延迟 requeue 语义不同，
  后续版本再评估延迟死信方案；
- 断线自重连：连接工厂 + backoff 重 Dial + 重新声明/订阅（消费侧自动，生产侧
  单次重建重试）。

## 失败闭环（cmd 命令，不做 admin 面）

```bash
./main -mode=cmd -cmd.name=failed:list   -cmd.args=target:listeners,page:1,size:20
./main -mode=cmd -cmd.name=failed:replay -cmd.args=target:listeners,id:12
./main -mode=cmd -cmd.name=failed:replay -cmd.args=target:jobs,name:example.simple
./main -mode=cmd -cmd.name=failed:mark   -cmd.args=target:listeners,id:12,compensated:true
```

- replay 的生产者**按 `[consumer].engine` 构造**（消费方在哪条总线就投回哪条，
  与 `[producer].engine` 独立、两段不一致也不投错）；
- job 重放按 JobName 从 registry 取当前 Run 闭包重触发（**存量** failed_jobs
  记录的 JobName 为常量 `crontab.funcJob` 的不可按名重放，只保增量）；
- 不做自动重试/自动重放：毒消息防重放风暴，人工确认是前置（反目标）。

## 生产端使用（业务代码）

```go
pusher, err := mqhelper.GetProducer()   // [producer].engine 显式必填；懒构造单例
if err != nil { ... }
err = pusher.Produce(ctx, "topic-name", []byte("message"))
```

生命周期由 queuer 运行器 Shutdown 统一收口，业务方勿自管。
