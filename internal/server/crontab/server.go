package crontab

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"server-api/internal/global"
	"server-api/internal/registry"
	"server-api/internal/store/failedstore"

	"github.com/gomooth/xerror"

	"github.com/gomooth/framework/app"
	"github.com/gomooth/pkg/job"

	"github.com/robfig/cron/v3"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	// cronMeterName cron 指标仪表归属（otel 全局 MeterProvider 的消费方
	// 标识，与 httpserver 的 "server-api.http" 同族）。
	cronMeterName = "server-api.cron"
	// cronExecMetric cron 执行计数器名（Prometheus 渲染为
	// cronjob_executions_total 系列）。
	cronExecMetric = "cronjob.executions"

	// outcomeSuccess / outcomeError 执行结果标签值。
	outcomeSuccess = "success"
	outcomeError   = "error"
)

var (
	cronMetricsOnce sync.Once
	cronExecCounter metric.Int64Counter
)

// tryLockFunc 锁获取注入缝（production-ready item 5，brief 钉死签名）：
//   - ok=true：拿到锁，release 为解锁闭包（调用方 defer）；
//   - ok=false 且 err=nil：锁被他持，本轮跳过；
//   - err!=nil：locker 不可用（未启用等），无锁照跑。
type tryLockFunc func(name string) (release func(), ok bool, err error)

// tryLock 默认实现走 global.Locker()；测试替换 + t.Cleanup 复位。
var tryLock tryLockFunc = defaultTryLock

// cronExecAdd cron 执行计数注入缝：测试替换 + t.Cleanup 复位（全局态纪律）。
var cronExecAdd func(name, outcome string) = defaultCronExecAdd

type server struct {
	ctx context.Context
	c   *cron.Cron
	// outcomes 每任务的轮次结果 cell（register 装配期写入，轮次期只读，
	// map 无并发写）。锁外层装饰器经它读取错误轮结果。
	outcomes map[string]*outcomeCell
}

func New(ctx context.Context) app.IApp {
	return &server{
		ctx:      ctx,
		c:        cron.New(),
		outcomes: make(map[string]*outcomeCell),
	}
}

func (s server) Start(_ context.Context) error {
	slog.Info("cronjob server starting...")

	// locker 未启用：任务将无锁照跑（decorate err 分支）——多实例部署会
	// 重复执行，启动告警一条（production-ready item 5）。
	if _, err := global.Locker(); err != nil {
		slog.Warn("cronjob locker unavailable, jobs run without distributed lock (多实例部署需启用 locker)", "err", err)
	}

	// 经 registry 装配清单注册定时任务（spec §9.9）
	for _, j := range registry.Jobs() {
		s.register(j)
	}

	s.c.Start()
	slog.Info("cronjob server started")
	return nil
}

func (s server) register(j registry.Job) {
	// jobName 前置修复（production-ready item 4）：pkg FromCommandJob 以 %T 取
	// 任务名，所有 job 包成同一 funcJob 适配器 → JobName 落库均为常量
	// "crontab.funcJob"。此处闭包绑定 registry 真名覆盖传入名（存量记录
	// 不可按名重放，只保增量）。AddJob 的日志行仍用 j.Name（真名）。
	wrapper := job.NewCronJobWrapper(
		job.WrapWithLogger(global.Log),
		job.WrapWithFailedSaver(s.failedSaverFor(j.Name)),
		// panic 轮错误归因（过渡件，A1 退役模板指标件时随删）：pkg panic
		// 路径的 recover 不走 failedSaver/错误计数——经 panicHandler 回标
		// outcome cell，外层装饰器才能计 outcome=error（归因终态归 pkg）。
		job.WrapWithPanicHandler(func(any) { s.markJobError(j.Name) }),
	)

	eid, err := s.c.AddJob(j.Spec, s.decorate(j.Name, wrapper.FromCommandJob(s.ctx, funcJob{j.Run})))
	if nil != err {
		slog.Error("cronjob register failed", "name", j.Name, "err", err)
		return
	}

	slog.Info("cronjob register success", "name", j.Name, "entryID", int(eid))
}

// decorate 外层装饰器（裁定 #14）：pkg 包装链（重试/日志/失败落库）之外
// 再包分布式锁 + 执行指标——锁占=本轮跳过（inner 不被调用，pkg 执行统计/
// 轮次 span 均不触发）；locker 不可用=无锁照跑；真实执行计数
// cronjob.executions{name,outcome}。
func (s server) decorate(name string, j cron.Job) cron.Job {
	return lockedJob{name: name, inner: j, cell: s.outcomeFor(name)}
}

// lockedJob 锁+指标外层装饰的 cron.Job。
type lockedJob struct {
	name  string
	inner cron.Job
	cell  *outcomeCell
}

func (l lockedJob) Run() {
	release, ok, err := tryLock(l.name)
	switch {
	case err != nil:
		// locker 不可用（未启用等）：无锁照跑（Start() 已告警一条，不再
		// 逐轮刷屏）。
	case !ok:
		// 锁被他持：本轮跳过——不执行、不计执行指标（外层位置保证
		// pkg 执行统计同样不触发）。
		return
	default:
		defer release()
	}

	// outcome：cron.Job.Run() 无返回值、错误在 pkg 链内消化（重试/日志/
	// 失败落库）——错误轮经 failedSaver 回调（先于 Run() 返回、同
	// goroutine）标记 cell，装饰器执行后读取计数。
	l.cell.begin()
	l.inner.Run()
	cronExecAdd(l.name, l.cell.take())
}

// outcomeCell 单任务轮次结果标记。begin（外层装饰器、每轮重置为
// success）→ markError（pkg 链内失败落库回调）→ take（装饰器读取）。
// 同任务轮次重叠（同进程锁可重入、或 locker 未启用）时后写覆盖先写，
// 重叠轮结果可能错标——该场景本就是病态长任务/降级形态，注释与
// job-cron.md 注明。
type outcomeCell struct {
	mu      sync.Mutex
	errored bool
}

func (c *outcomeCell) begin() {
	c.mu.Lock()
	c.errored = false
	c.mu.Unlock()
}

func (c *outcomeCell) markError() {
	c.mu.Lock()
	c.errored = true
	c.mu.Unlock()
}

func (c *outcomeCell) take() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.errored {
		return outcomeError
	}
	return outcomeSuccess
}

// outcomeFor 取（或惰性建）任务的 outcome cell。仅 register 装配期调用
// （单 goroutine），轮次期经 lockedJob 持有的指针只读。
func (s server) outcomeFor(name string) *outcomeCell {
	oc, ok := s.outcomes[name]
	if !ok {
		oc = &outcomeCell{}
		s.outcomes[name] = oc
	}
	return oc
}

// markJobError 错误轮结果标记（失败落库回调入口处调用）：外层锁装饰器
// 计数 outcome=error 的数据源。零值 server（无 outcomes map，仅旧测试
// 形态）时查找落空为 no-op。
func (s server) markJobError(name string) {
	if oc := s.outcomes[name]; oc != nil {
		oc.markError()
	}
}

// defaultTryLock tryLock 默认实现：global.Locker() 取锁实例（未启用返回
// err——照跑分支）；锁键 jobTask:{任务名}。Lock/UnLock 均用
// context.Background()：注入缝无轮次 ctx 可传，且解锁不得用已取消的
// 轮次 ctx（失败落库 WithoutCancel 同款理由）。
func defaultTryLock(name string) (func(), bool, error) {
	lk, err := global.Locker()
	if err != nil {
		return nil, false, err
	}

	key := "jobTask:" + name
	if err := lk.Lock(context.Background(), key); err != nil {
		// 拿不到锁（被他持/Redis 故障）：归入「本轮跳过」分支——err 分支
		// 语义是「locker 不可用=照跑」，真实原因在此记日志不上抛。
		slog.Warn("cronjob get lock failed, skip this round", "name", name, "key", key, "err", err)
		return nil, false, nil
	}

	return func() { _ = lk.UnLock(context.Background(), key) }, true, nil
}

// defaultCronExecAdd 真实计数闭包：只消费 otel API（全局 MeterProvider 由
// internal/telemetry 装配，metrics 关=noop 零开销，同 httpserver 形态）。
// Add 用 context.Background()：外层装饰器无轮次 ctx（pkg 链内才有）。
func defaultCronExecAdd(name, outcome string) {
	cronExecInstruments().Add(context.Background(), 1, metric.WithAttributes(
		attribute.String("name", name),
		attribute.String("outcome", outcome),
	))
}

// cronExecInstruments 惰性装配指标仪表（sync.Once 全进程一次）。创建失败
// 仅记日志并沿用返回句柄（otel 契约：出错时返回可用 noop instrument）。
func cronExecInstruments() metric.Int64Counter {
	cronMetricsOnce.Do(func() {
		var err error
		cronExecCounter, err = otel.Meter(cronMeterName).Int64Counter(cronExecMetric,
			metric.WithDescription("cron 任务执行数（name/outcome 维度）"))
		if err != nil {
			slog.Error("create cron executions counter failed", "name", cronExecMetric, "err", err)
		}
	})
	return cronExecCounter
}

// failedSaverFor 返回绑定任务名的失败落库闭包（覆盖 pkg %T 常量缺陷）。
func (s server) failedSaverFor(name string) func(ctx context.Context, jobName string, in []string, err error) {
	return func(ctx context.Context, jobName string, in []string, err error) {
		s.failedSaver(ctx, name, in, err)
	}
}

// funcJob 将 registry 的 Run 函数适配为 job.ICommandJob
type funcJob struct {
	run func(context.Context) error
}

func (f funcJob) Run(ctx context.Context, _ ...string) error {
	return f.run(ctx)
}

// failedSaver 失败落库（pkg job v0.4.0 契约：ctx 即该轮次链路——失败记录
// 与轮次 span 同 trace）。超时/停机取消的轮次 ctx 先经 WithoutCancel 剥离
// 取消传播（链路值保留）：落库在已取消 ctx 下必然失败，而失败记录恰在
// 超时/停机路径最需留痕（pkg 侧 v0.4.1 起回调内已修，此处兜底幂等无害）。
func (s server) failedSaver(ctx context.Context, jobName string, in []string, err error) {
	// 错误轮 outcome 标记（先于落库、不依赖 DB 成败）：外层锁装饰器计数
	// outcome=error 的数据源（cron.Job Run() 无返回值，错误结果只有此
	// 回调能透出到外层）。
	s.markJobError(jobName)

	ctx = context.WithoutCancel(ctx)
	db, derr := global.Database().Get("platform")
	if nil != derr {
		slog.ErrorContext(ctx, "cronjob failed saver get db failed", "err", derr)
		return
	}

	argsBytes, _ := json.Marshal(in)
	payloadBytes, _ := json.Marshal(xerror.ParsePayload(err))

	if serr := failedstore.SaveJobFailure(ctx, db, failedstore.JobFailure{
		Name:    jobName,
		Args:    string(argsBytes),
		Payload: string(payloadBytes),
		Errors:  xerror.StackTrace(err),
	}); serr != nil {
		slog.ErrorContext(ctx, "cronjob failed saver failed", "err", serr)
	}
}

func (s server) Shutdown(_ context.Context) error {
	defer slog.Info("cronjob server stop")

	if s.c != nil {
		s.c.Stop()
	}

	return nil
}
