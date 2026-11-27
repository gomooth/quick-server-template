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
	wrapper := job.NewCronJobWrapper(
		job.WrapWithLogger(global.Log),
		job.WrapWithFailedSaver(s.failedSaver),
	)

	eid, err := s.c.AddJob(j.Spec, wrapper.FromCommandJob(s.ctx, funcJob{j.Run}))
	if nil != err {
		slog.Error("cronjob register failed", "name", j.Name, "err", err)
		return
	}

	slog.Info("cronjob register success", "name", j.Name, "entryID", int(eid))
}

// funcJob 将 registry 的 Run 函数适配为 job.ICommandJob
type funcJob struct {
	run func(context.Context) error
}

func (f funcJob) Run(ctx context.Context, _ ...string) error {
	return f.run(ctx)
}

func (s server) failedSaver(jobName string, in []string, err error) {
	db, derr := global.Database().Get("platform")
	if nil != derr {
		slog.ErrorContext(s.ctx, "cronjob failed saver get db failed", "err", derr)
		return
	}

	argsBytes, _ := json.Marshal(in)
	payloadBytes, _ := json.Marshal(xerror.ParsePayload(err))

	if serr := failedstore.SaveJobFailure(context.Background(), db, failedstore.JobFailure{
		Name:    jobName,
		Args:    string(argsBytes),
		Payload: string(payloadBytes),
		Errors:  xerror.StackTrace(err),
	}); serr != nil {
		slog.ErrorContext(s.ctx, "cronjob failed saver failed", "err", serr)
	}
}

func (s server) Shutdown(_ context.Context) error {
	defer slog.Info("cronjob server stop")

	if s.c != nil {
		s.c.Stop()
	}

	return nil
}
