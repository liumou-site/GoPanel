// taskcfg.go 配置文件 [task] 段应用到任务日志模块。
//
// 只做一件事：把「任务日志文件保留份数」交给 internal/service/tasklog。
// 默认 200（<=0 视为未配置，沿用默认）；环境变量 GOPANEL_TASK_MAX_LOG_FILES
// 经 config 接线表优先于配置文件。启动时先轮转一次，回收上次运行遗留的超额日志。
package app

import (
	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	taskartifact "cnb.cool/liumou_site/Panel/GoPanel/internal/service/taskartifact"
	tasklog "cnb.cool/liumou_site/Panel/GoPanel/internal/service/tasklog"

	"go.uber.org/zap"
)

// applyTaskConfig 应用 [task] 段，并清理超额的历史任务日志与过期任务产物。
//
// 两处清理都落在启动时：任务日志按份数轮转（默认 200），任务产物按时间
// （24 小时）回收 —— 都是「不需要常驻定时器」的低频维护动作。
func applyTaskConfig(cfg config.TaskConfig) {
	tasklog.SetMaxFiles(cfg.MaxLogFiles)
	if removed := tasklog.Rotate(); removed > 0 {
		logger.Info(`任务日志轮转`,
			zap.Int(`removed`, removed), zap.Int(`keep`, tasklog.MaxFiles()))
	}
	if removed := taskartifact.Cleanup(); removed > 0 {
		logger.Info(`任务产物过期回收`, zap.Int(`removed`, removed))
	}
}
