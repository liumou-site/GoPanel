// Package sshguard SSH 守护功能模块（基于 cnb.cool/liuyi178/ssh-guardian）。
//
// 守护内置在面板进程中：不创建独立 systemd 服务，监控循环以 goroutine 运行，
// 面板重启时按持久化的开关状态自动恢复。职责：
//   - 监控宿主机 sshd 运行状态 / 端口监听 / 配置完整性，异常时自动重启并
//     还原配置（多版本备份，由库提供原语）；完整监控周期直接复用库的
//     Info.RunOnce 功能模块（备份→检查→恢复，随库 v1.5.5 引入）；
//   - 「开启 / 关闭 / 重启 / 状态 / 日志」管理入口（handler/ssh 调用）。
//
// 部署形态：仅支持二进制宿主机安装；可用性取决于 Linux、root 与 systemd
// （恢复流程需 systemctl 操作 sshd）三者齐备。
package sshguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	glsm "cnb.cool/liuyi178/library/glsm"
	sshguardlib "cnb.cool/liuyi178/ssh-guardian/model"
	"go.uber.org/zap"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/kv"
	sshs "cnb.cool/liumou_site/Panel/GoPanel/internal/service/ssh"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
)

// defaultInterval 守护检测间隔（秒，库默认值）
const defaultInterval = 180

// defaultSSHPort 未检测到 sshd 端口时的兜底值
const defaultSSHPort = 22

// defaultBackupDir 守护备份目录（与上游 ssh-guardian 命令行默认值一致）
const defaultBackupDir = `/usr/local/.ssh`

// guardianConfigFile 守护配置文件路径（变量以便测试注入临时路径）
var guardianConfigFile = `/etc/ssh-guardian/config.toml`

// KV 开关存储（面板重启后自动恢复监控循环）
const (
	kvType  = `sshguard`
	kvKey   = `enabled`
	kvValue = `1`
)

// ErrUnavailable 当前环境不支持（非 Linux / 非 root / 无 systemd）
var ErrUnavailable = errors.New(`当前环境不支持 SSH 守护功能（需要 Linux、root 权限与 systemd）`)

// ErrNotEnabled 守护尚未开启
var ErrNotEnabled = errors.New(`SSH 守护未开启`)

// Available 当前环境是否支持开启 SSH 守护（Linux、root、systemd 齐备；
// 恢复流程需 systemctl 操作 sshd，故 systemd 仍为前置条件）
func Available() bool {
	return runtime.GOOS == `linux` && os.Geteuid() == 0 && systemdExists()
}

func systemdExists() bool {
	_, err := os.Stat(`/run/systemd/system`)
	return err == nil
}

// Status SSH 守护状态。
type Status struct {
	Available   bool   `json:"available"`   // 当前环境是否支持
	Initialized bool   `json:"initialized"` // 守护配置已初始化（config.toml 存在）
	Enabled     bool   `json:"enabled"`     // 已开启（面板重启后自动恢复监控）
	Running     bool   `json:"running"`     // 监控循环运行中
	Interval    int    `json:"interval"`    // 检测间隔（秒，取自守护配置）
	Uptime      string `json:"uptime"`      // 本次监控运行时长

	// 配置信息（初始化后有效；未初始化时为空/零值）
	ConfigFile     string `json:"config_file"`     // 守护配置文件（config.toml 绝对路径）
	Source         string `json:"source"`          // SSH 配置源目录（sshd_config 所在目录）
	BackupDir      string `json:"backup_dir"`      // 配置备份目录（多版本备份）
	Port           int    `json:"port"`            // SSH 监听端口
	DefaultInstall bool   `json:"default_install"` // 是否系统包安装（false = 编译安装）

	// 守护统计（KV 持久化，面板重启后延续）
	CheckCount   int64  `json:"check_count"`   // 累计监控周期数
	RecoverCount int64  `json:"recover_count"` // 累计成功恢复次数（检出异常后本周期恢复正常）
	LastCheck    string `json:"last_check"`    // 最近检查时间（空表示尚无记录）
	LastRecover  string `json:"last_recover"`  // 最近成功恢复时间（空表示尚未发生）
}

// GetStatus 返回守护状态（任何环境都可调用；不支持时 Available=false）。
func GetStatus() *Status {
	st := &Status{
		Available:   Available(),
		Initialized: configExists(),
		Enabled:     enabledFlag(),
		Running:     loopRunning(),
		Interval:    intervalFromConfig(),
	}
	if st.Running {
		st.Uptime = formatDuration(time.Since(loopStarted))
	}
	if cfg := loadConfigSafe(); cfg != nil {
		st.ConfigFile = guardianConfigFile
		st.Source = cfg.Paths.Source
		st.BackupDir = cfg.Paths.BackupDir
		st.Port = cfg.Service.ListenPort
		st.DefaultInstall = cfg.Service.IsDefault
	}
	st.CheckCount, st.RecoverCount, st.LastCheck, st.LastRecover = statSnapshot()
	return st
}

// Enable 开启守护：写守护配置（库模式，不再创建独立 systemd 服务单元），
// 持久化开关并启动面板内监控循环。interval 为检测间隔（秒），<=0 取默认值。
func Enable(interval int) error {
	if !Available() {
		return ErrUnavailable
	}
	injectLogHandler() // 先注入库日志，InitConfig / 监控周期的明细均被面板日志系统接管
	if interval <= 0 {
		interval = defaultInterval
	}
	if err := sshguardlib.InitConfig(sshguardlib.InitConfigParams{
		Source: resolveSSHSource(),
		Target: defaultBackupDir,
		Port:   resolveSSHPort(),
		Sec:    interval,
		China:  true,
	}); err != nil {
		return fmt.Errorf(`初始化 SSH 守护失败: %w`, err)
	}
	disableLegacyUnit() // 清理旧版本残留的独立服务（幂等）
	if err := setEnabledFlag(true); err != nil {
		return fmt.Errorf(`保存守护开关失败: %w`, err)
	}
	return startLoop()
}

// Disable 关闭守护：停止监控循环并清除持久开关；配置与备份保留，便于重新开启。
func Disable() error {
	if !Available() {
		return ErrUnavailable
	}
	if err := setEnabledFlag(false); err != nil {
		return fmt.Errorf(`保存守护开关失败: %w`, err)
	}
	stopLoop()
	disableLegacyUnit()
	return nil
}

// Restart 重启监控循环（重载守护配置）。
func Restart() error {
	if !Available() {
		return ErrUnavailable
	}
	if !enabledFlag() {
		return ErrNotEnabled
	}
	stopLoop()
	return startLoop()
}

// Logs 返回守护模块最近日志（环形缓冲，最多保留 loopLogMax 条）。
func Logs(lines int) (string, error) {
	if lines <= 0 || lines > 1000 {
		lines = 100
	}
	return loopLogs(lines), nil
}

// Boot 面板启动时恢复守护：已开启则自动启动监控循环
// （替代原独立 systemd 服务的开机自启），失败仅记日志不阻塞启动。
func Boot() {
	if !Available() || !enabledFlag() {
		return
	}
	injectLogHandler() // 面板重启后重新注入库日志处理器
	if err := startLoop(); err != nil {
		logger.SSHGuardianWarn(`SSH 守护监控循环恢复失败`, zap.Error(err))
		return
	}
	logger.SSHGuardianInfo(`SSH 守护监控循环已随面板启动恢复`)
}

// ---- 内部工具 ----

// configExists 守护配置是否已初始化。
func configExists() bool {
	_, err := os.Stat(guardianConfigFile)
	return err == nil
}

// enabledFlag 读取持久化开关。
func enabledFlag() bool {
	v, ok, err := kv.New().GetValue(kvType, kvKey)
	if err != nil {
		logger.Warn(`读取 SSH 守护开关失败`, zap.Error(err))
		return false
	}
	return ok && v == kvValue
}

// setEnabledFlag 写持久化开关。
func setEnabledFlag(v bool) error {
	if v {
		return kv.New().SetValue(kvType, kvKey, kvValue, `string`)
	}
	return kv.New().DeleteValue(kvType, kvKey)
}

// loadConfigSafe 读取守护配置；缺失 / 解析失败返回 nil（供状态装配复用）。
func loadConfigSafe() *sshguardlib.Config {
	cfg, err := sshguardlib.LoadConfig(guardianConfigFile)
	if err != nil || cfg == nil {
		return nil
	}
	return cfg
}

// intervalFromConfig 守护检测间隔（配置缺失或非法时回退默认值）。
func intervalFromConfig() int {
	if cfg := loadConfigSafe(); cfg != nil && cfg.Service.Interval > 0 {
		return cfg.Service.Interval
	}
	return defaultInterval
}

// resolveSSHPort 解析当前 sshd 监听端口（写入守护配置，检测失败时回退 22）。
func resolveSSHPort() int {
	port := defaultSSHPort
	if status := sshs.SSHStatus(); status != nil {
		if parsed, err := strconv.Atoi(strings.TrimSpace(status.Port)); err == nil && parsed > 0 && parsed < 65536 {
			port = parsed
		}
	}
	return port
}

// resolveSSHSource 解析 SSH 配置目录。
// 系统包安装时库内部固定使用 /etc/ssh（传入值不生效）；编译安装时库直接
// 使用传入值——取 sshd_config 实际所在目录（如 /usr/local/etc/ssh）。
func resolveSSHSource() string {
	if cfg := strings.TrimSpace(sshs.SSHManagerSvc.ConfigPath()); cfg != `` {
		return filepath.Dir(cfg)
	}
	return `/etc/ssh`
}

// disableLegacyUnit 清理旧版本残留的独立 ssh-guardian systemd 服务（幂等）：
// 旧实现的单元 ExecStart 指向面板二进制，残留时会在面板重启后被 systemd
// 再次拉起造成端口冲突，开启 / 启动恢复时一律顺带清除。
func disableLegacyUnit() {
	if !sshguardlib.IsServiceRegistered() {
		return
	}
	_ = sshguardlib.StopSSHGuardianService()
	_ = sshguardlib.DisableSSHGuardianService()
	if svc, err := glsm.NewService(`ssh-guardian`, ``, ``, ``); err == nil && svc != nil {
		_ = svc.RemoveService()
	}
	logger.SSHGuardianInfo(`已清理旧版本残留的 ssh-guardian systemd 服务`)
}

// formatDuration 运行时长展示（x天x小时x分 / x小时x分 / x分钟）。
func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf(`%d天%d小时%d分钟`, days, hours, minutes)
	case hours > 0:
		return fmt.Sprintf(`%d小时%d分钟`, hours, minutes)
	default:
		return fmt.Sprintf(`%d分钟`, minutes)
	}
}
