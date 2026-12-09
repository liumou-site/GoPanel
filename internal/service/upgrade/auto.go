// auto.go 自动检查更新：后台定时执行 Check() 并把「发现新版本 / 新构建」
// 推送到站内消息通知（internal/service/notify）。
//
// 设计要点：
//   - 周期取环境变量 GOPANEL_UPGRADE_INTERVAL（Go duration，如 30m / 6h），
//     缺省 6 小时；取 0 / off 关闭自动检查（页面进入时的手动检查不受影响）。
//   - 启动后延迟 autoInitialDelay 再做首次检查：启动阶段避免与建库 /
//     商店同步抢外网与日志注意力。
//   - 通知去重：同一「最新版本 / 最新构建」只通知一次，已通知标记持久化在
//     配置目录 upgrade_notified.json（重启后不重复打扰）；用户忽略版本时
//     完全不通知（与检查结果里的 Ignored 标记同口径）。
//   - 检查结果缓存在内存（LastCheck 接口），前端可用其展示而无需等待实时请求。
package upgrade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// 默认与固定时长
const (
	// autoCheckInterval 缺省检查周期
	autoCheckInterval = 6 * time.Hour
	// autoInitialDelay 启动后首次检查的延迟
	autoInitialDelay = time.Minute
	// notifiedFileName 已通知标记的持久化文件名（位于配置目录）
	notifiedFileName = `upgrade_notified.json`
)

// parseAutoInterval 解析自动检查周期：空取缺省；0 / off 关闭；非法取缺省。
func parseAutoInterval(raw string) time.Duration {
	raw = strings.ToLower(strings.TrimSpace(raw))
	switch raw {
	case ``, `default`:
		return autoCheckInterval
	case `0`, `off`, `never`, `disabled`:
		return 0
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	return autoCheckInterval
}

// notifiedState 已通知标记的持久化结构
type notifiedState struct {
	// Key 触发过通知的最新版本 / 构建标识（notifyKeyOf 生成）
	Key string `json:"key"`
	// At 通知时间（unix 秒）
	At int64 `json:"at"`
}

// notifyKeyOf 检查结果对应的去重键：稳定通道用版本号，开发通道用发布时间
// （版本号恒为 dev，只有发布时间能区分构建）。
func notifyKeyOf(info upgradedata.Info) string {
	if strings.Compare(info.Channel, ChannelDev) == 0 {
		return `dev@` + strconv.FormatInt(info.LatestBuiltAt, 10)
	}
	return `stable@v` + info.LatestVersion
}

// publishNotify 站内消息发布（包级变量供单测替换）
var publishNotify = func(level, title, content string) {
	notifysvc.Svc.Publish(level, title, content)
}

// StartAutoCheck 启动后台自动检查（幂等；进程生命周期内单 goroutine）。
func (s *Service) StartAutoCheck() {
	s.autoOnce.Do(func() {
		interval := parseAutoInterval(os.Getenv(envInterval))
		if interval <= 0 {
			logger.UpgradeInfo(`自动检查更新已关闭`,
				zap.String(`env`, envInterval), zap.String(`value`, os.Getenv(envInterval)))
			return
		}
		s.notified = s.loadNotifiedState()
		go s.autoCheckLoop(interval)
		logger.UpgradeInfo(`自动检查更新已启动`,
			zap.Duration(`interval`, interval),
			zap.Duration(`first_delay`, autoInitialDelay))
	})
}

// autoCheckLoop 周期检查循环（启动延迟 → 检查 → 休眠，串行执行不重叠）
func (s *Service) autoCheckLoop(interval time.Duration) {
	time.Sleep(autoInitialDelay)
	for {
		s.autoCheckOnce()
		time.Sleep(interval)
	}
}

// autoCheckOnce 执行一次自动检查：缓存结果；发现新版本 / 新构建且未通知过时
// 推送站内消息并持久化已通知标记。
func (s *Service) autoCheckOnce() {
	info := s.Check()
	s.mu.Lock()
	s.lastAuto = &info
	s.autoCheckedAt = time.Now().Unix()
	s.mu.Unlock()
	// 发现新版本 / 新构建时推送站内通知（与手动检查共用去重标记）
	s.NotifyCheck(info)
}

// NotifyCheck 检查结果接入站内通知：发现新版本 / 新构建且未通知过时推送。
// 手动检查（仪表盘 / 升级页）与自动检查共用同一段去重标记，同一版本只
// 通知一次，避免重复打扰。
func (s *Service) NotifyCheck(info upgradedata.Info) {
	if !info.HasUpdate || info.Ignored || strings.Compare(info.Message, ``) == 0 {
		return
	}
	key := notifyKeyOf(info)
	s.mu.Lock()
	already := strings.Compare(s.notified.Key, key) == 0
	s.mu.Unlock()
	if already {
		return
	}
	title := autoNotifyTitle(info)
	publishNotify(notifydata.LevelInfo, title, info.Message)
	state := notifiedState{Key: key, At: time.Now().Unix()}
	if err := s.saveNotifiedState(state); err != nil {
		// 落盘失败只影响「重启后是否重复通知」，不阻断本次通知
		logger.UpgradeWarn(`保存已通知标记失败`, zap.Error(err))
	}
	s.mu.Lock()
	s.notified = state
	s.mu.Unlock()
	logger.UpgradeInfo(`检查发现更新，已推送站内消息`,
		zap.String(`channel`, info.Channel), zap.String(`key`, key))
}

// autoNotifyTitle 通知标题与级别
func autoNotifyTitle(info upgradedata.Info) string {
	if strings.Compare(info.Channel, ChannelDev) == 0 {
		return `开发通道发现新构建`
	}
	return `发现新版本 v` + info.LatestVersion
}

// configDirFn 配置目录取值（包级变量供单测重定向落盘位置）
var configDirFn = ConfigDir

// notifiedStatePath 已通知标记文件路径（配置目录内）
func notifiedStatePath() string {
	return filepath.Join(configDirFn(), notifiedFileName)
}

// loadNotifiedState 读取已通知标记（缺失 / 损坏按未通知处理）
func (s *Service) loadNotifiedState() notifiedState {
	raw, err := os.ReadFile(notifiedStatePath())
	if err != nil {
		return notifiedState{}
	}
	var state notifiedState
	if err := json.Unmarshal(raw, &state); err != nil {
		return notifiedState{}
	}
	return state
}

// saveNotifiedState 写回已通知标记
func (s *Service) saveNotifiedState(state notifiedState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDirFn(), 0o750); err != nil {
		return err
	}
	return os.WriteFile(notifiedStatePath(), raw, 0o600)
}

// LastCheck 最近一次自动检查的结果（尚未执行过返回 nil）
func (s *Service) LastCheck() (*upgradedata.Info, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastAuto == nil {
		return nil, 0
	}
	info := *s.lastAuto
	return &info, s.autoCheckedAt
}
