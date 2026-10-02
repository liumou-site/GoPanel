// Package sshguard SSH 守护功能集成（基于 gitee.com/liumou_site/ssh-guardian）。
//
// ssh-guardian 以 systemd 服务形态守护宿主机 sshd：监控服务运行状态、端口
// 监听与配置文件完整性，异常时自动重启服务并还原配置，支持多版本备份与
// 开机自启。面板仅做「开关 + 状态 + 日志」的管理入口，守护循环由独立
// systemd 服务（ssh-guardian.service）承载，面板重启不影响守护运行。
//
// 部署形态：仅支持二进制宿主机安装；功能可用性取决于 Linux、root 与
// systemd 三者是否齐备（Available=false 时前端隐藏入口）。
package sshguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	sshguard "gitee.com/liumou_site/ssh-guardian/model"

	sshs "cnb.cool/liumou.site/GoPanel/internal/service/ssh"
)

// defaultInterval 守护检测间隔（秒，库默认值）
const defaultInterval = 180

// defaultSSHPort 未检测到 sshd 端口时的兜底值
const defaultSSHPort = 22

// defaultBackupDir 守护备份目录（与上游 ssh-guardian 命令行默认值一致）
const defaultBackupDir = `/usr/local/.ssh`

// guardianConfigFile 守护配置文件路径
const guardianConfigFile = `/etc/ssh-guardian/config.toml`

// ErrUnavailable 当前环境不支持（非 Linux / 非 root / 无 systemd）
var ErrUnavailable = errors.New(`当前环境不支持 SSH 守护功能（需要 Linux、root 权限与 systemd）`)

// Available 当前环境是否支持开启 SSH 守护（Linux、root、systemd 齐备）
func Available() bool {
	if runtime.GOOS != `linux` {
		return false
	}
	if os.Geteuid() != 0 {
		return false
	}
	if _, err := os.Stat(`/run/systemd/system`); err != nil {
		return false
	}
	return true
}

// Status SSH 守护服务状态。
type Status struct {
	Available   bool   `json:"available"`    // 当前环境是否支持（环境不满足时为 false）
	Registered  bool   `json:"registered"`   // systemd 服务是否已安装
	Running     bool   `json:"running"`      // 是否运行中
	Enabled     bool   `json:"enabled"`      // 是否开机自启
	ActiveState string `json:"active_state"` // systemd 原始状态（active/inactive/failed/unknown）
	Uptime      string `json:"uptime"`       // 运行时长
	Interval    int    `json:"interval"`     // 检测间隔（秒，取自守护配置；未安装时为默认值）
}

// GetStatus 返回守护服务实时状态（任何环境都可调用；不支持时 Available=false）
func GetStatus() *Status {
	st := &Status{Available: Available(), Interval: defaultInterval}
	if !st.Available {
		return st
	}
	st.Registered = sshguard.IsServiceRegistered()
	st.Running = sshguard.IsServiceRunning()
	st.Enabled = sshguard.IsServiceEnabled()
	if status, err := sshguard.GetServiceStatus(); err == nil && status != nil {
		st.ActiveState = status.ActiveState
	}
	if uptime, err := sshguard.GetServiceUptime(); err == nil {
		st.Uptime = uptime
	}
	if cfg, err := sshguard.LoadConfig(guardianConfigFile); err == nil && cfg != nil {
		if cfg.Service.Interval > 0 {
			st.Interval = cfg.Service.Interval
		}
	}
	return st
}

// resolveSSHPort 解析当前 sshd 监听端口（写入守护配置，检测失败时回退 22）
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
// 使用传入值——取 sshd_config 实际所在目录（如 /usr/local/etc/ssh），
// 避免空路径触发「Source path does not exist」。
func resolveSSHSource() string {
	if cfg := strings.TrimSpace(sshs.SSHManagerSvc.ConfigPath()); cfg != `` {
		return filepath.Dir(cfg)
	}
	return `/etc/ssh`
}

// Enable 开启守护：首次安装时初始化配置并注册 systemd 服务，随后启动并设开机自启。
// interval 为检测间隔（秒），<=0 时取默认值。
//
// 上游 v1.5.3 起 InstallPath 留空即不再复制二进制，生成的 systemd 单元
// ExecStart 直接使用面板自身二进制并追加 `-port <N> -lang <zh|en>` 参数，
// 由面板内的守护模式入口（app 启动编排 + RunDaemon）承接守护循环。
// 上游 v1.5.4 起 InitConfig 默认进入库模式（不建服务单元），面板建单元
// 必须显式传 CreateService=true；glsm 建单元依赖 $HOME 的问题已由上游
// EnsureHomeDir 内置兜底（systemd/容器无 HOME 环境按 /root → /tmp 回落）。
func Enable(interval int) error {
	if !Available() {
		return ErrUnavailable
	}
	if interval <= 0 {
		interval = defaultInterval
	}
	// 服务未注册时先初始化：检测 ssh 环境、写 /etc/ssh-guardian/config.toml、
	// 生成 systemd 单元（库内部完成 Linux/root/systemd 三重环境校验）
	if !sshguard.IsServiceRegistered() {
		if err := sshguard.InitConfig(sshguard.InitConfigParams{
			Source:        resolveSSHSource(),
			Target:        defaultBackupDir,
			Port:          resolveSSHPort(),
			Sec:           interval,
			China:         true,
			CreateService: true,
		}); err != nil {
			return fmt.Errorf(`初始化 SSH 守护失败: %w`, err)
		}
	}
	if err := sshguard.StartSSHGuardianService(); err != nil {
		return err
	}
	return sshguard.EnableSSHGuardianService()
}

// Disable 关闭守护：停止服务并取消开机自启（配置与备份保留，便于重新开启）
func Disable() error {
	if !Available() {
		return ErrUnavailable
	}
	if err := sshguard.StopSSHGuardianService(); err != nil {
		return err
	}
	return sshguard.DisableSSHGuardianService()
}

// Restart 重启守护服务
func Restart() error {
	if !Available() {
		return ErrUnavailable
	}
	return sshguard.RestartSSHGuardianService()
}

// Logs 返回守护服务最近日志（journalctl -u ssh-guardian）
func Logs(lines int) (string, error) {
	if !Available() {
		return ``, ErrUnavailable
	}
	if lines <= 0 || lines > 1000 {
		lines = 100
	}
	return sshguard.GetServiceLogs(lines)
}
