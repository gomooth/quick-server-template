// engines.go 全仓唯一 MQ 消费引擎 wiring 点（spec §5.5）：
// 消费引擎经 mqhelper.RegisterEngine 登记，queuer 运行器按
// [consumer].engine 查表构造（注册表与 job/command/consumer 的
// registry 模式同构）。删引擎 = 删对应两行 + go mod tidy。
// 已知例外（Phase 2 收敛）：internal/mqhelper/producer.go 仍
// import mq-kafka（生产侧注册表化归 Phase 2）。
package queuer

import (
	"server-api/internal/config"
	"server-api/internal/mqhelper"

	"github.com/gomooth/mq"
	mqhttpsqs "github.com/gomooth/mq-httpsqs"
	mqkafka "github.com/gomooth/mq-kafka"
	mqredis "github.com/gomooth/mq-redis"
)

func init() {
	// FailedHandler 四引擎统一注入（spec §5.3 用户拍板：失败可见性对称，
	// redis/httpsqs 自此写 failed_listener 行）。rabbit 引擎 Phase 2 加入。
	mqhelper.RegisterEngine("redis", func() (mq.IConsumeServer, error) {
		rc := config.Current().Consumer.Redis
		return mqredis.NewEngine(mqredis.EngineConfig{
			Addr:          rc.Addr,
			Password:      rc.Password,
			DB:            rc.DB,
			FailedHandler: failedHandler,
		})
	})

	mqhelper.RegisterEngine("kafka", func() (mq.IConsumeServer, error) {
		return mqkafka.NewEngine(mqkafka.EngineConfig{
			Addrs:         config.Current().Consumer.Kafka.Addrs,
			FailedHandler: failedHandler,
		})
	})

	mqhelper.RegisterEngine("httpsqs", func() (mq.IConsumeServer, error) {
		hc := config.Current().Consumer.HTTPSQS
		return mqhttpsqs.NewEngine(mqhttpsqs.EngineConfig{
			Addr:          hc.Addr,
			Password:      hc.Password,
			TimeoutSec:    hc.Timeout,
			FailedHandler: failedHandler,
		})
	})
}
