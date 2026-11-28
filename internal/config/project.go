package config

import "server-api/internal/logger"

// 项目配置
type ProjectConfig struct {
	// 服务配置
	Server struct {
		// User 用户端端口（:8000，面向登录用户，JWT 鉴权独立）
		User httpServerConfig `toml:"user"`

		// Admin 管理端端口（:8001，面向管理后台，JWT 鉴权独立）
		Admin httpServerConfig `toml:"admin"`

		// Resource 上传等静态资源配置（端口共享：上传域名与目录不属任何端口）
		Resource struct {
			Host string `toml:"host"` // 资源域名
			Path string `toml:"path"` // 资源上传目录
		} `toml:"resource"`

		// OpenAPI 三方开放面（:8002，AppID + 签名）
		OpenAPI struct {
			Addr string `toml:"addr"`
			Host string `toml:"host"`

			// Cache 缓存配置
			Cache redisConfig `toml:"cache"`

			// 签名调试（仅非生产环境使用）
			SignDebugEnabled bool   `toml:"sign_debug_enabled"`
			SignDebugAppID   string `toml:"sign_debug_app_id"` // 默认 "sign-debugger"
			SignDebugSecret  string `toml:"sign_debug_secret"` // 默认 "sign-debugger-secret"
		} `toml:"openapi"`
	} `toml:"server"`

	// 数据
	Data struct {
		// 持久存储数据库
		Persistent struct {
			Enabled     bool `toml:"enabled"`      // 是否启用
			AutoMigrate bool `toml:"auto_migrate"` // 是否自动迁移

			Connects []dBConnectConfig `toml:"connects"` // db 连接
		} `toml:"persistent"`

		// redis 配置
		Redis redisConfig

		// es 配置
		ElasticSearch struct {
			URLs         []string `toml:"urls"`
			SniffEnabled bool     `toml:"sniff_enabled"`
			DebugEnabled bool     `toml:"debug_enabled"`
		} `toml:"elasticsearch"`

		// locker 配置
		Locker struct {
			Enabled bool
			Engine  string
			Redis   redisConfig
		}

		// cache 配置
		Cache struct {
			Enabled bool
			Engine  string
			Redis   redisConfig
		}
	}

	// Modules 模块私有配置段（[modules.<name>]，spec §9.7）
	Modules map[string]ModuleConfig `toml:"modules"`

	// Consumer 消费者配置
	Consumer consumerConfig `toml:"consumer"`
	// Producer
	Producer producerConfig `toml:"producer"`

	// App 配置
	App struct {
		ID                 string `toml:"id"`
		Name               string `toml:"name"`
		Env                string `toml:"env"`                  // 系统环境: prod/production-生产环境，local-本地环境
		ClearExampleFile   bool   `toml:"clear_example_file"`   // 是否自动删除样例文件
		ClearConfigFile    bool   `toml:"clear_config_file"`    // 启动后是否自动删除配置文件
		WatchConfigEnabled bool   `toml:"watch_config_enabled"` // 监听配置文件变更，自动更新配置
		Secret             string `toml:"secret"`               // 密钥：jwt 认证等

		// pprof 调试服务（默认关闭；启用后仅本机可达，goroutineleak 等运行期诊断）
		PProfEnabled bool   `toml:"pprof_enabled"`
		PProfAddr    string `toml:"pprof_addr"` // 默认 127.0.0.1:6060

		// 日志配置
		Log logger.LogConfig `toml:"log"`

		// 链路追踪配置
		Trace Trace `toml:"trace"`

		// 指标配置
		Metrics Metrics `toml:"metrics"`

		// 管理后台配置
		Admin struct {
			Account  string // 管理员帐号
			Password string // 管理员密码
		}
	}
}

// Trace 链路追踪配置（[app.trace]，装配见 internal/telemetry）。
type Trace struct {
	Enabled      bool    `toml:"enabled"`       // 是否启用链路追踪（关闭 = 全局 noop，零开销）
	OtlpEndpoint string  `toml:"otlp_endpoint"` // OTLP collector 地址（host:port，http:// 前缀自动剥离；空 = 不上报）
	SampleRatio  float64 `toml:"sample_ratio"`  // 采样率（0-1，越界收敛；0 = 全丢弃、1 = 全采样）
	DbSpan       bool    `toml:"db_span"`       // 是否生成数据库 span（GORM 插件）
	RedisSpan    bool    `toml:"redis_span"`    // 是否生成 Redis span（go-redis hook）
}

// Metrics 指标配置（[app.metrics]，装配见 internal/telemetry）。
// 本段不支持热重载（与 Trace 同）：provider 进程级单例，改动需重启。
type Metrics struct {
	Enabled      bool   `toml:"enabled"`       // 总开关（关闭 = 维持 noop，零开销）
	OtlpEndpoint string `toml:"otlp_endpoint"` // OTLP collector 地址（空 = 不上报；http:// 前缀自动剥离，语义同 trace）
	PromAddr     string `toml:"prom_addr"`     // Prometheus 出口地址（enabled 且非空才监听；默认 127.0.0.1:6061 仅本机）
}

type httpServerConfig struct {
	Addr string `toml:"addr"`
	Host string `toml:"host"`

	// Cache 缓存配置
	Cache redisConfig `toml:"cache"`

	// CORS 跨域白名单（[server.<port>].cors；prod 未配置 = 拒绝跨域 + 启动 warn）
	CORS corsConfig `toml:"cors"`

	// Session 会话配置：DB 为该端口会话 Redis DB（0 取端口默认：user=10、admin=11），
	// 不同 DB 即键空间隔离——同一用户两端登录互不顶号、注销不连坐（spec §17-2）
	Session sessionConfig `toml:"session"`

	// RateLimit 登录限流（[server.<port>].rate_limit；enabled 缺省=开）
	RateLimit rateLimitConfig `toml:"rate_limit"`

	// Audit 管理端审计（[server.admin].audit；enabled 默认关、显式开启；
	// 仅 admin 段使用——审计中间件只挂管理端端口）
	Audit auditConfig `toml:"audit"`
}

// auditConfig 管理端审计配置。Enabled 默认 false（用户裁定 2026-11-28：
// 默认关、显式开启、false 不迁移），TOML 缺省即零值=关；每请求读取
// （热更生效，见 internal/audit）。表登记随启动态门控（见
// internal/bootstrap/migrations.go）——热开而未建表时写入走丢批路径。
type auditConfig struct {
	Enabled bool `toml:"enabled"`
}

// rateLimitConfig 登录限流配置。Enabled 为 *bool：nil=默认开（安全默认），
// 显式 false 才关闭；限额 <=0 取默认（IP 10/min、账号 5/min）。
type rateLimitConfig struct {
	Enabled          *bool `toml:"enabled"`
	IPPerMinute      int64 `toml:"ip_per_minute"`
	AccountPerMinute int64 `toml:"account_per_minute"`
}

// CORS 配置（[server.<port>].cors）。Origins 形如 "https://admin.example.com"
// 或 "https://*.example.com"（单层子域通配，见 config.OriginMatcher）。
type corsConfig struct {
	Origins []string `toml:"origins"`
}

// ModuleConfig 模块私有配置。
type ModuleConfig struct {
	DBConnect string `toml:"db_connect"` // 数据库连接名（默认 platform）
}

type sessionConfig struct {
	DB int `toml:"db"`
}

type dBConnectConfig struct {
	Name        string // 连接名称
	Dsn         string // 连接
	Driver      string `toml:"type"`          // 数据库类型
	MaxIdle     int    `toml:"max_idle"`      // 最大空闲连接数
	MaxOpen     int    `toml:"max_open"`      // 最大连接数
	LogMode     bool   `toml:"log_mode"`      // 是否打印SQL
	MaxLifeTime int    `toml:"max_life_time"` // 连接存活时间
}

type redisConfig struct {
	Enabled        bool   `toml:"enabled"`
	Addr           string `toml:"addr"`            // 地址
	Password       string `toml:"auth"`            // 密码
	DB             int    `toml:"db"`              // 数据库
	Idle           int    `toml:"idle"`            // 最大连接数
	Active         int    `toml:"active"`          // 一次性活跃
	Wait           bool   `toml:"wait"`            // 是否等待空闲连接
	ConnectTimeout int64  `toml:"connect_timeout"` // 连接超时时间， 毫秒
}

type consumerConfig struct {
	// Engine 消费引擎：redis（默认）/ kafka / httpsqs / rabbitmq
	Engine string `toml:"engine"`

	Kafka struct {
		Addrs []string `toml:"addrs"`
	}

	Redis redisConfig `toml:"redis"`

	HTTPSQS struct {
		Addr     string `toml:"addr"`    // 地址
		Password string `toml:"auth"`    // 密码
		Timeout  int64  `toml:"timeout"` // 连接超时时间
	} `toml:"httpsqs"`

	RabbitMQ struct {
		URL      string `toml:"url"`      // amqp://guest:guest@127.0.0.1:5672/
		Exchange string `toml:"exchange"` // 交换机（默认空=默认交换机，routing key 即 queue 名）
	} `toml:"rabbitmq"`
}

type producerConfig struct {
	// Engine 生产引擎：显式必填、无缺省（未配置即报错，防存量 kafka 部署静默切引擎）
	Engine string `toml:"engine"`

	Kafka struct {
		Addrs []string `toml:"addrs"`
	}

	Redis redisConfig `toml:"redis"`

	HTTPSQS struct {
		Addr       string `toml:"addr"`    // 地址
		Password   string `toml:"auth"`    // 密码
		TimeoutSec int64  `toml:"timeout"` // 连接超时时间（秒）
	} `toml:"httpsqs"`

	RabbitMQ struct {
		URL      string `toml:"url"`
		Exchange string `toml:"exchange"`
	} `toml:"rabbitmq"`
}
