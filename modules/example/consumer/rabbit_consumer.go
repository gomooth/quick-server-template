package consumer

import (
	"context"
	"log/slog"

	"github.com/gomooth/mq"
)

// RabbitHandler rabbitmq 消费者处理器（引擎构造统一走平台 engines.go 注册表，
// 模块只声明 registry.Consumer{Engine: "rabbitmq", Handle: ...}）。
var RabbitHandler mq.IHandler = mq.FuncHandler(func(ctx context.Context, msg mq.Message) error {
	slog.InfoContext(ctx, "rabbit consumer receive", "data", string(msg.Data))
	return nil
})
