// engines.go 全仓唯一 MQ 驱动 wiring 点（spec §5.5）：
// 消费与生产引擎经 mqhelper.RegisterEngine/RegisterProducer 登记，
// queuer 运行器按 [consumer].engine 查表构造（注册表与 job/command/
// consumer 的 registry 模式同构）。删引擎 = 删对应注册块 + go mod tidy；
// 本文件之外（含 server.go 与 mqhelper）零驱动 import。
package queuer

import (
	"server-api/internal/config"
	"server-api/internal/mqhelper"

	"github.com/gomooth/mq"
	mqhttpsqs "github.com/gomooth/mq-httpsqs"
	mqkafka "github.com/gomooth/mq-kafka"
	mqredis "github.com/gomooth/mq-redis"
	mqrabbit "github.com/gomooth/mq-rabbit"
)

func init() {
	// FailedHandler 四引擎统一注入（spec §5.3 用户拍板：失败可见性对称，
	// redis/httpsqs/rabbit 自此写 failed_listener 行）。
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

	mqhelper.RegisterEngine("rabbitmq", func() (mq.IConsumeServer, error) {
		rc := config.Current().Consumer.RabbitMQ
		return mqrabbit.NewEngine(mqrabbit.EngineConfig{
			URL:           rc.URL,
			Exchange:      rc.Exchange,
			FailedHandler: failedHandler,
		})
	})
}

// 生产侧注册（[producer].engine 显式必填——mqhelper 守门；构造面归各驱动仓，
// 单例/选择/生命周期归平台 mqhelper，spec §5.5 用户拍板）。
func init() {
	mqhelper.RegisterProducer("redis", func() (mq.IProducer, error) {
		pc := config.Current().Producer.Redis
		return mqredis.NewProducer(mqredis.ProducerConfig{
			Addr:     pc.Addr,
			Password: pc.Password,
			DB:       pc.DB,
		}), nil
	})

	mqhelper.RegisterProducer("kafka", func() (mq.IProducer, error) {
		kc := config.Current().Producer.Kafka
		return mqkafka.NewProducer(mqkafka.ProducerConfig{Addrs: kc.Addrs}), nil
	})

	mqhelper.RegisterProducer("httpsqs", func() (mq.IProducer, error) {
		hc := config.Current().Producer.HTTPSQS
		return mqhttpsqs.NewProducer(mqhttpsqs.ProducerConfig{
			Addr:       hc.Addr,
			Password:   hc.Password,
			TimeoutSec: hc.TimeoutSec,
		})
	})

	mqhelper.RegisterProducer("rabbitmq", func() (mq.IProducer, error) {
		rc := config.Current().Producer.RabbitMQ
		return mqrabbit.NewProducer(mqrabbit.ProducerConfig{
			URL:      rc.URL,
			Exchange: rc.Exchange,
		})
	})
}
