// auto_apply.go 闲时自动更新调度器：窗口内自动检查 → 下载升级包 → 替换重启。
//
// 与自动检查（auto.go，只通知不应用）互补：本调度器在用户配置的检测窗口内
// （默认 00:00-06:00）自动应用更新。闸门顺序：
//  1. 设置启用（KV system.upgrade_auto，见 auto_settings.go；保存后 Wake 立即生效）；
//  2. 当前时刻在检测窗口内（支持跨午夜）；
//  3. CheckAndDownload 内部闸门：通道禁用（GOPANEL_UPGRADE_DISABLED）、
//     已是最新 / 本地版本更新不降级、被忽略版本、非二进制形态（manual
//     无可用附件）都不会真正下载；
//  4. 下载成功后延迟数秒执行 RestartProcess：同 PID exec 替换重启，
//     等待通知落库 / 日志落盘后再退出进程，systemd 与请求方均无感知。
//
// stop/wake 范式与镜像仓库连接检测（registry_check_scheduler.go）一致：
// 上一轮未结束时跳过本轮，避免下载堆积；保存设置立即唤醒一轮。
package upgrade

import (
	"sync"
	"time"

	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

const (
	// autoApplyTick 窗口内自动检测的轮询周期
	autoApplyTick = 15 * time.Minute
	// autoApplyBootDelay 启动后首轮延迟（避开启动阶段的建库 / 同步竞争）
	autoApplyBootDelay = 2 * time.Minute
	// autoApplyRestartDelay 升级包就绪到执行替换重启的延迟（让通知 / 日志落库）
	autoApplyRestartDelay = 5 * time.Second
)

// AutoApplyScheduler 闲时自动更新调度器。
type AutoApplyScheduler struct {
	svc      *Service
	stopCh   chan struct{}
	wakeCh   chan struct{}
	stopOnce sync.Once
	started  sync.Once
	running  sync.Mutex
}

// GlobalAutoApplyScheduler 全局调度器（服务启动时启动）。
var GlobalAutoApplyScheduler = NewAutoApplyScheduler(UpgradeSvc)

// NewAutoApplyScheduler 创建绑定指定升级服务的调度器。
func NewAutoApplyScheduler(svc *Service) *AutoApplyScheduler {
	return &AutoApplyScheduler{
		svc:    svc,
		stopCh: make(chan struct{}),
		wakeCh: make(chan struct{}, 1),
	}
}

// Start 启动后台调度（幂等）。
func (s *AutoApplyScheduler) Start() {
	s.started.Do(func() {
		go s.loop()
		logger.UpgradeInfo(`闲时自动更新调度已启动`,
			zap.Duration(`tick`, autoApplyTick), zap.Duration(`first_delay`, autoApplyBootDelay))
	})
}

// Stop 停止调度。
func (s *AutoApplyScheduler) Stop() {
	s.stopOnce.Do(func() { close(s.stopCh) })
}

// Wake 唤醒调度器立即执行一轮（设置保存后调用；未启用 / 不在窗口时直接跳过）。
func (s *AutoApplyScheduler) Wake() {
	if s == nil {
		return
	}
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

// loop 调度主循环：启动延迟 → 执行 → 休眠，串行执行不重叠。
func (s *AutoApplyScheduler) loop() {
	timer := time.NewTimer(autoApplyBootDelay)
	defer timer.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-s.wakeCh:
			// 设置保存后立即按新开关 / 窗口跑一轮，不必等旧定时器到点
		case <-timer.C:
		}
		s.RunOnce()
		timer.Reset(autoApplyTick)
	}
}

// RunOnce 执行一轮闲时自动更新；未启用、不在窗口或上一轮未结束时静默跳过。
func (s *AutoApplyScheduler) RunOnce() {
	cfg := UpgradeAutoSettingsGet()
	if cfg == nil || !cfg.Enabled {
		return
	}
	if !inWindow(time.Now(), cfg.WindowStart, cfg.WindowEnd) {
		return
	}
	if !s.running.TryLock() {
		logger.UpgradeWarn(`上一轮闲时自动更新尚未结束，跳过本轮`)
		return
	}
	defer s.running.Unlock()
	s.autoApplyOnce()
}

// autoApplyOnce 在窗口内执行一次「检查 → 下载 → 替换重启」。
func (s *AutoApplyScheduler) autoApplyOnce() {
	info, enqueued, err := s.svc.CheckAndDownload(upgradedata.RecordSourceAuto)
	// 缓存检查结果：升级页 last-check 与「闲时自动检测」共用同一份展示
	s.svc.mu.Lock()
	s.svc.lastAuto = &info
	s.svc.autoCheckedAt = time.Now().Unix()
	s.svc.mu.Unlock()
	if err != nil {
		logger.UpgradeWarn(`闲时自动更新检查 / 下载失败`, zap.Error(err))
		return
	}
	if !enqueued {
		logger.UpgradeInfo(`闲时自动检查完成，无需更新`, zap.String(`message`, info.Message))
		return
	}
	logger.UpgradeInfo(`闲时自动更新：升级包已下载，稍后自动替换重启`,
		zap.String(`version`, info.LatestVersion))
	publishNotify(notifydata.LevelInfo, `闲时自动更新（v`+info.LatestVersion+`）`,
		`已在闲时窗口内自动下载升级包并替换重启，面板将短暂不可用；如异常可到升级页回滚。`)
	go func() {
		time.Sleep(autoApplyRestartDelay)
		if rerr := RestartProcess(); rerr != nil {
			logger.UpgradeError(`闲时自动更新重启失败（升级包保留，下次重启生效）`, zap.Error(rerr))
		}
	}()
}

// inWindow 判断本地时刻是否落在 [start, end) 检测窗口内（HH:MM）。
// start > end 表示跨午夜窗口（如 22:00-06:00）；起止相同视为未配置有效窗口；
// 任一端非法（含空值）一律返回 false，由调用方的设置归一化兜底默认值。
func inWindow(now time.Time, start, end string) bool {
	startMin, okStart := parseHM(start)
	endMin, okEnd := parseHM(end)
	if !okStart || !okEnd || startMin == endMin {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if startMin < endMin {
		return cur >= startMin && cur < endMin
	}
	return cur >= startMin || cur < endMin
}

// parseHM 解析 HH:MM 为当日分钟数；非法格式返回 false。
func parseHM(value string) (int, bool) {
	if len(value) != 5 || value[2] != ':' {
		return 0, false
	}
	h, m := value[:2], value[3:]
	if !isDigits(h) || !isDigits(m) {
		return 0, false
	}
	hours, mins := int(h[0]-'0')*10+int(h[1]-'0'), int(m[0]-'0')*10+int(m[1]-'0')
	if hours > 23 || mins > 59 {
		return 0, false
	}
	return hours*60 + mins, true
}

// isDigits 判断是否为两位 ASCII 数字。
func isDigits(s string) bool {
	return len(s) == 2 && s[0] >= '0' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9'
}
