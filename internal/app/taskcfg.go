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

// applyStartupConfig 应用启动期配置：加载配置文件、下发 [log] / [task] 段、
// 注入访问管控与自检日志，返回启动是否应就此终止。
//
// 从 run 拆出（funlen 语句数门禁）：这一段的主题是「配置就位」，
// 与 run 里命令行参数解析、服务启动两条主线分开后各自更好读。
func applyStartupConfig(confFile string) (cfg *config.Config, ok bool) {
	cfg, err := config.Load(confFile)
	if err != nil {
		logger.DBInitError(`加载配置失败`,
			zap.String(`config`, confFile),
			zap.String(`hint`, "检查配置文件语法与 db.type 取值（可选 sqlite / mysql / mariadb / postgres，默认 sqlite），"+
				"或改用环境变量 DB_TYPE / GOPANEL_DB_TYPE 配置"),
			zap.Error(err),
		)
		logStartupSnapshot()
		return cfg, false
	}
	// 配置文件 [log] 段在此应用（环境变量优先）：目录 / 单文件上限 / 级别的
	// 最终值决定后续专用日志（db-init.log / upgrade.log / install.log）的落点，
	// 必须先于数据库初始化（db-init.log 首次打开）生效
	applyLogConfig(cfg.Log)
	// [task] 段（任务日志保留份数）：在任务中心恢复中断任务之前生效，
	// 启动即回收超额日志，避免长期运行后任务日志目录无限增长
	applyTaskConfig(cfg.Task)

	// 宿主机终端 IP 白名单与文件管理根目录边界（配置文件驱动，仅 shell 可修改）：
	// 注入失败（白名单条目非法）直接退出，避免带病运行
	if err := applyAccessGuards(cfg); err != nil {
		logger.Error(`访问管控配置非法`, zap.Error(err))
		return cfg, false
	}
	// 白名单类（终端 allow_ips / 路径围栏 dirs）启动配置监听：改完文件数秒内
	// 自动生效，不再需要重启面板（见 guards_watch.go）
	WatchAccessGuards(cfg)

	// 自检先于「数据库连接」输出：两条自检日志按顺序写进 db-init.log，
	// 失败时阅读该文件即可看到最终生效的类型 / 主机 / 库名与全部环境变量取值
	logStartupConfig(cfg)
	logStartupSnapshot()
	return cfg, true
}
