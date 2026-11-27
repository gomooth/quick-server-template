package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"server-api/internal/global"
	"server-api/internal/registry"
)

// Command 执行一次性命令（-mode=cmd）：命令经 registry 装配清单登记（spec §9.11）。
func Command(cnf Param) error {
	if err := initialize(cnf); nil != err {
		return fmt.Errorf("initialize failed: %w", err)
	}

	conf := cnf.CMDParam
	ctx := context.Background()

	if cmd, ok := registry.CommandByName(conf.Name); ok {
		// cmd.timeout 接线（spec §13-10：>0 秒时包裹执行超时）
		if conf.Timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, time.Duration(conf.Timeout)*time.Second)
			defer cancel()
		}

		if err := cmd.Run(ctx, parseCMDArgs(conf.Args)); nil != err {
			slog.Error("command failed", "task", conf.Name, "args", conf.Args, "err", err)
		}
	} else {
		// 沿用现状语义：未知名 warn 不致命
		slog.Warn("command not found", "task", conf.Name)
	}

	slog.Info("command done", "name", conf.Name)

	// 一次性命令同样释放 initialize 阶段注册的基础设施资源（模式对齐 Boot）
	releaseCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := global.Release(releaseCtx); err != nil {
		slog.Error("global release failed", "err", err)
	}

	return nil
}

// parseCMDArgs 将 "k:v" 形态的参数解析为 map（沿用 helper.NewCMDArgs 的约定）。
func parseCMDArgs(args []string) map[string]string {
	m := make(map[string]string, len(args))
	for _, a := range args {
		if i := strings.Index(a, ":"); i > 0 {
			m[a[:i]] = a[i+1:]
		}
	}
	return m
}
