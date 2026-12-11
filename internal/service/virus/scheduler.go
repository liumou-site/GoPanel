// scheduler.go 每日定时扫描。
//
// 为什么不复用系统 crontab：crontab 只能跑 shell 命令，面板没有对外暴露扫描
// 命令行入口；把定时逻辑留在进程内，扫描仍走任务中心（进度 / 日志 / 取消齐全）。
// 代价是面板停机当天的扫描不会补跑 —— 只维护「每天至多一次」的语义。
package virus

import (
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"

	"go.uber.org/zap"
)

// schedulerInterval 调度检查间隔（分钟级足够，扫描时间精度是分钟）。
const schedulerInterval = 30 * time.Second

// StartScheduler 启动每日扫描调度（测试环境不启动）。
func (s *Service) StartScheduler(env string) {
	if strings.EqualFold(env, `test`) {
		return
	}
	go s.scheduleLoop()
}

// scheduleLoop 调度主循环。
func (s *Service) scheduleLoop() {
	ticker := time.NewTicker(schedulerInterval)
	defer ticker.Stop()
	for range ticker.C {
		s.runScheduleOnce(time.Now())
	}
}

// runScheduleOnce 检查并触发一次定时扫描（幂等：同一天只触发一次）。
func (s *Service) runScheduleOnce(now time.Time) {
	settings, err := s.Settings()
	if err != nil {
		return
	}
	if strings.Compare(settings.ScheduleEnabled, virusdata.FlagOn) != 0 {
		return
	}
	if strings.Compare(strings.TrimSpace(settings.ScanPath), ``) == 0 {
		return
	}
	if strings.Compare(now.Format(`15:04`), settings.ScanTime) != 0 {
		return
	}
	today := now.Format(`2006-01-02`)
	if strings.Compare(settings.LastAutoDate, today) == 0 {
		return
	}
	// 先落日期再起任务：即使任务创建失败也不会在同一分钟反复重试
	settings.LastAutoDate = today
	if err = s.repo.SaveSetting(settings); err != nil {
		logger.Warn(`记录定时扫描日期失败`, zap.Error(err))
		return
	}
	if _, err = s.StartScan(&virusdata.ScanRequest{
		Path:   settings.ScanPath,
		Source: virusdata.SourceSchedule,
	}); err != nil {
		logger.Warn(`定时扫描启动失败`, zap.String(`path`, settings.ScanPath), zap.Error(err))
	}
}
