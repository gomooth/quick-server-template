---
paths:
  - "/modules/**"
---

# 消费者约定

## NOTE 注释约定

所有注册函数中使用 `// NOTE:` 标记新功能位置，新代码加在 NOTE 之后。

## Consumer 组织

在 `modules/<模块>/consumer/` 下按引擎分文件（平铺，与 example 模块一致）：

```
modules/example/consumer/
├── topic.go              # topic/group 常量
├── redis_consumer.go     # redis 引擎 handler
├── kafka_consumer.go     # kafka 引擎 handler
└── httpsqs_consumer.go   # httpsqs 引擎 handler
```

## 统一处理器接口

所有消费者使用 `mq.IHandler` 接口（`github.com/gomooth/mq`），可通过 `mq.FuncHandler` 将函数转为接口：

```go
// mq.IHandler 接口
type IHandler interface {
    Handle(ctx context.Context, msg Message) error
}

// 函数式快捷方式
var Handler mq.IHandler = mq.FuncHandler(func(ctx context.Context, msg mq.Message) error {
    // 处理消息
    return nil
})
```

`mq.Message` 包含字段：`Data []byte`、`Queue string`，以及引擎专属访问器（如 `msg.HttpsqSPosition()`、`msg.KafkaGroup()`）。

## 各引擎 handler（模块只声明 handler，引擎构造归平台）

```go
// modules/<模块>/consumer/redis_consumer.go
package consumer

import (
    "context"
    "log/slog"

    "github.com/gomooth/mq"
)

var RedisHandler mq.IHandler = mq.FuncHandler(func(ctx context.Context, msg mq.Message) error {
    slog.InfoContext(ctx, "redis consumer receive", "data", string(msg.Data))
    return nil
})
```

kafka/httpsqs 同构（httpsqs 可用 `msg.HttpsqSPosition()`）。**不要在模块内自建引擎/客户端**——引擎构造统一在 `internal/server/queuer/engines.go` 注册表（平台唯一 wiring 点），失败落库（failedstore）由平台统一注入。

## 注册入口（模块 Register 登记进 registry）

消费者经模块 `Register()` 以 `registry.Consumer` 登记，引擎由 `[consumer].engine` 配置决定，不存在模块级引擎选择：

```go
// modules/<模块>/<模块>.go
func Register() {
    registry.RegisterConsumer(registry.Consumer{
        Engine: "redis",                    // ∈ redis / kafka / httpsqs / rabbitmq(Phase 2)
        Topic:  "test",
        Handle: bridgeHandler(consumer.RedisHandler),
    })
    registry.RegisterConsumer(registry.Consumer{
        Engine: "kafka",
        Topic:  consumer.TopicExampleData,  // topic 常量定义在模块 consumer 包
        Group:  consumer.GroupExampleRecorder,
        Handle: bridgeHandler(consumer.KafkaConsumer),
    })
}
```

kafka 引擎的 consumer group 经 `Group` 字段传入（内部转 `mq.WithGroup()`）。

- 消费失败的落库（failed_listener）与重试耗尽由平台 engines.go 统一注入 FailedHandler，模块无需自理
- `bridgeHandler` 将 `mq.IHandler` 适配为 registry 的归一化 Handle 签名（见 example 模块）

## 消息生产者（internal/mqhelper）

```go
// internal/mqhelper
pusher, err := mqhelper.GetProducer() // 双返回值；未配置 addrs 或已关闭返回 error
if err != nil { ... }
err = pusher.Produce(ctx, consumer.TopicExampleData, []byte("message"))
```

配置来自 `[producer]` 段（`engine` 显式必填无缺省——未配置即报错；kafka/redis/httpsqs/rabbitmq 四引擎段已配齐）。生产者由 GetProducer 懒构造懒建连（拿到即可 Produce），生命周期由 queuer 运行器 Shutdown 统一收口，业务方勿自管。

## 引擎裁剪（克隆者）

不用某引擎：删 `internal/server/queuer/engines.go` 对应注册块 + `go mod tidy`，该驱动仓及独占依赖（如 sarama）整个从构建消失。
