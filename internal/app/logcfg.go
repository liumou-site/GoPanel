// logcfg.go 配置文件 [log] 段应用到日志模块。
//
// 优先级（高 → 低）：环境变量 GOPANEL_LOG_* > 配置文件 [log] > 内置默认值。
// 环境变量在 logger.Init（启动最早期）已经生效；这里只补配置文件的取值，
// 全部应用后调用 Reload 重建输出（主日志 + db-init / upgrade / install 专用日志），
// 时点在数据库初始化之前，保证专用日志落在新目录并按新上限轮转。
package app

import (
	"os"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// applyLogConfig 应用配置文件 [log] 段（环境变量优先，见文件头说明）。
func applyLogConfig(cfg config.LogConfig) {
	if strings.Compare(os.Getenv(logger.EnvLogDir), "") == 0 && strings.Compare(cfg.Dir, "") != 0 {
		logger.SetLogDir(cfg.Dir)
	}
	if strings.Compare(os.Getenv(logger.EnvLogLevel), "") == 0 && strings.Compare(cfg.Level, "") != 0 {
		logger.SetLevel(cfg.Level)
	}
	if strings.Compare(os.Getenv(logger.EnvLogFileLevel), "") == 0 && strings.Compare(cfg.FileLevel, "") != 0 {
		logger.SetFileLevel(cfg.FileLevel)
	}
	if cfg.MaxSizeMB > 0 {
		logger.SetFileMaxSizeMB(cfg.MaxSizeMB)
	}
	logger.Reload()
}
