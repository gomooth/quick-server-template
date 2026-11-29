// Package registry 是模块装配中心：各模块经装配清单把面/任务/命令/
// 消费者登记进来，端口运行器与 crontab/command/queuer 按端口与类别取出挂载。
// 平台层 internal/* 不 import 任何模块；唯一中心（modules 清单）由 mooth 生成维护。
package registry

import (
	"context"
	"log/slog"
	"sync"

	"github.com/gin-gonic/gin"
)

// Port 端口名：一张受众面一个端口，各端口鉴权独立。
type Port string

const (
	PortUser    Port = "user"    // 用户端（:8000）
	PortAdmin   Port = "admin"   // 管理端（:8001）
	PortOpenAPI Port = "openapi" // 三方开放面
)

var (
	mu                sync.Mutex
	routeSet          = make(map[Port][]func(*gin.Engine))
	portMiddlewareSet = make(map[Port][]func() []gin.HandlerFunc)
	jobList           []Job
	commands          = make(map[string]Command)
	mqList            []Consumer
	bootHooks         []func(ctx context.Context) error
	migrations        []func(ctx context.Context) error
)

// RegisterBootHook 登记启动钩子：在基础设施初始化与迁移完成后执行
// （模块自治的启动职责，如 account 的管理员种子）。
func RegisterBootHook(fn func(ctx context.Context) error) {
	if fn == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	bootHooks = append(bootHooks, fn)
}

// BootHooks 取全部启动钩子（注册顺序）。
func BootHooks() []func(ctx context.Context) error {
	mu.Lock()
	defer mu.Unlock()
	return bootHooks
}

// RegisterMigration 登记迁移钩子：表的所有者（模块或平台 store）声明自己的
// AutoMigrate，经 MigrateData 统一执行（auto_migrate 配置门控， // 迁移所有权分布式——消除迁移侧与模块侧的双份模型定义）。
func RegisterMigration(fn func(ctx context.Context) error) {
	if fn == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	migrations = append(migrations, fn)
}

// Migrations 取全部迁移钩子（注册顺序）。
func Migrations() []func(ctx context.Context) error {
	mu.Lock()
	defer mu.Unlock()
	return migrations
}

// RegisterRoutes 登记某端口的一组路由挂载函数（可多模块追加，按注册顺序挂载）。
func RegisterRoutes(port Port, mount func(*gin.Engine)) {
	if mount == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	routeSet[port] = append(routeSet[port], mount)
}

// Routes 取某端口的全部挂载函数（注册顺序）。
func Routes(port Port) []func(*gin.Engine) {
	mu.Lock()
	defer mu.Unlock()
	return routeSet[port]
}

// RegisterPortMiddleware 登记某端口的面级中间件工厂（可多模块追加，按注册
// 顺序挂载；factory 在端口装配期调用——返回 nil 表示该件禁用不挂载）。
// 面级件随端口 setup closure 装配、先于一切面路由注册（B 波 spec D4：
// gin Use 只对后续路由生效，面挂载序=modules.go 清单序不可依赖——
// 实现带模块依赖时这是 R1 下模块→平台的唯一通道，RegisterRoutes 同族）。
func RegisterPortMiddleware(port Port, factory func() []gin.HandlerFunc) {
	if factory == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	portMiddlewareSet[port] = append(portMiddlewareSet[port], factory)
}

// PortMiddlewares 取某端口的面级中间件工厂（注册顺序）。
func PortMiddlewares(port Port) []func() []gin.HandlerFunc {
	mu.Lock()
	defer mu.Unlock()
	return portMiddlewareSet[port]
}

// Job 定时任务登记项：Name 用于失败落库与日志，Spec 为 cron 表达式。
type Job struct {
	Name string
	Spec string
	Run  func(ctx context.Context) error
}

// RegisterJob 登记定时任务（crontab 运行器统一包装日志/失败落库）。
func RegisterJob(j Job) {
	mu.Lock()
	defer mu.Unlock()
	jobList = append(jobList, j)
}

// Jobs 取全部定时任务。
func Jobs() []Job {
	mu.Lock()
	defer mu.Unlock()
	return jobList
}

// Command 一次性命令登记项：args 为 key:value 解析后的参数表。
type Command struct {
	Name string
	Run  func(ctx context.Context, args map[string]string) error
}

// RegisterCommand 登记一次性命令；重名 warn 跳过（沿用现状语义）。
func RegisterCommand(c Command) {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := commands[c.Name]; ok {
		slog.Warn("command duplicate registration, skip", "name", c.Name)
		return
	}
	commands[c.Name] = c
}

// CommandByName 按名取一次性命令。
func CommandByName(name string) (Command, bool) {
	mu.Lock()
	defer mu.Unlock()
	c, ok := commands[name]
	return c, ok
}

// Consumer 消费者登记项：Engine ∈ {redis, kafka, httpsqs}，
// Handle 为归一化消息处理签名（引擎适配由 queuer 运行器完成）。
type Consumer struct {
	Engine string
	Topic  string
	Group  string
	Handle func(ctx context.Context, topic string, payload []byte) error
}

// RegisterConsumer 登记消费者。
func RegisterConsumer(c Consumer) {
	mu.Lock()
	defer mu.Unlock()
	mqList = append(mqList, c)
}

// Consumers 取全部消费者。
func Consumers() []Consumer {
	mu.Lock()
	defer mu.Unlock()
	return mqList
}
