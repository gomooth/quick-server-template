package consumer

import (
	"context"
	"log/slog"

	"github.com/gomooth/mq"
)

// HttpSQSHandler HTTPSQS 消费者处理器（引擎构造统一走平台 engines.go 注册表，
// 模块只声明 registry.Consumer{Engine: "httpsqs", Handle: ...}）。
var HttpSQSHandler mq.IHandler = mq.FuncHandler(func(ctx context.Context, msg mq.Message) error {
	pos, _ := msg.HttpsqSPosition()
	slog.InfoContext(ctx, "httpsqs consumer receive", "data", string(msg.Data), "pos", pos)
	return nil
})
