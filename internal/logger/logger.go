package logger

import (
	"log/slog"
	"path"

	pkglogger "github.com/gomooth/framework/logger"
)

const defaultLogPath = "storage/logs"

func New(cnf LogConfig, category string) *slog.Logger {
	logPath := defaultLogPath
	if len(cnf.Dir) > 0 {
		logPath = cnf.Dir
	}
	logPath = path.Join(logPath, category)

	base := pkglogger.NewFileLogger(
		logPath,
		pkglogger.WithLevelString(cnf.Level),
		pkglogger.WithFormatString(cnf.FormatText), // 非 "json"（含空串）一律 text
		pkglogger.WithStdPrint(cnf.StdPrint),
	)

	// Ship 开启时包远端扇出（双写本地文件与晚挂载的远端槽，见 fanout.go）
	if cnf.Ship.Enabled {
		return slog.New(newFanoutHandler(base.Handler()))
	}
	return base
}
