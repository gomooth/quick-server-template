package boot

import (
	"context"
	"fmt"
	"log/slog"

	jobapp "server-api/app/job"
	"server-api/boot/internal/command"
)

func Command(cnf Param) error {
	if err := initialize(cnf); nil != err {
		return fmt.Errorf("initialize failed: %w", err)
	}

	conf := cnf.CMDParam
	ctx := context.Background()
	cmd := command.NewCommand(ctx, conf.Timeout)

	// 注册所有命令
	jobapp.CMDRegister(cmd)

	// 执行命令
	cmd.Execute(conf.Name, conf.Args...)

	slog.Info("command done", "name", conf.Name)
	return nil
}
