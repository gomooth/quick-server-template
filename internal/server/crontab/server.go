package crontab

import (
	"context"
	"encoding/json"
	"log/slog"
	"server-api/internal/global"
	"server-api/internal/registry"
	"server-api/internal/store/failedstore"

	"github.com/gomooth/xerror"

	"github.com/gomooth/pkg/framework/app"
	"github.com/gomooth/pkg/job"

	"github.com/robfig/cron/v3"
)

type server struct {
	ctx context.Context
	c   *cron.Cron
}

func New(ctx context.Context) app.IApp {
	return &server{
		ctx: ctx,
		c:   cron.New(),
	}
}

func (s server) Start(_ context.Context) error {
	slog.Info("cronjob server starting...")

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
	)

	eid, err := s.c.AddJob(j.Spec, wrapper.FromCommandJob(s.ctx, funcJob{j.Run}))
	if nil != err {
		slog.Error("cronjob register failed", "name", j.Name, "err", err)
		return
	}

	slog.Info("cronjob register success", "name", j.Name, "entryID", int(eid))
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
