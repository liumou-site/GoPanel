// Package sshguard SSH 守护功能模块（基于 cnb.cool/liuyi178/ssh-guardian）。
//
// 守护内置在面板进程中：不创建独立 systemd 服务，监控循环以 goroutine 运行，
// 面板重启时按持久化的开关状态自动恢复。职责：
//   - 监控宿主机 sshd 运行状态 / 端口监听 / 配置完整性，异常时自动重启并
//     还原配置（多版本备份，由库提供原语）；完整监控周期直接复用库的
//     Info.RunOnce 功能模块（备份→检查→恢复，随库 v1.5.5 引入）；
//   - 「开启 / 关闭 / 重启 / 状态 / 日志」管理入口（handler/ssh 调用）；
//   - 支持手动指定 SSH 服务名与配置源目录：库不提供服务名配置项，故这两项由
//     面板持有（custom.go），启用时严格校验（validate.go），监控周期按自定义
//     服务名接管检查与抢救重启（loop.go），源目录作为库的 Source 透传。
//
// 目录分工：启用 / 参数应用见 enable.go，自定义配置见 custom.go，
// 校验见 validate.go，监控循环见 loop.go，统计见 stats.go。
//
// 部署形态：仅支持二进制宿主机安装；可用性取决于 Linux、root 与 systemd
// （恢复流程需 systemctl 操作 sshd）三者齐备。
package sshguard

import (
	"errors"
	"os"
	"runtime"
	"time"

	glsm "cnb.cool/liuyi178/library/glsm"
	sshguardlib "cnb.cool/liuyi178/ssh-guardian/model"
	"go.uber.org/zap"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/kv"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
)

// defaultInterval 守护检测间隔（秒，库默认值）
const defaultInterval = 180

// defaultSSHPort 未检测到 sshd 端口时的兜底值
const defaultSSHPort = 22

// defaultBackupDir 守护备份目录（与上游 ssh-guardian 命令行默认值一致）
const defaultBackupDir = `/usr/local/.ssh`

// defaultServiceName 自动探测失败时兜底的服务名
const defaultServiceName = `sshd`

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

	// 自定义项（面板侧配置：留空表示按环境自动探测）
	Service         string `json:"service"`           // 实际使用的 SSH 服务名
	CustomService   string `json:"custom_service"`    // 自定义服务名（空 = 自动探测）
	CustomSourceDir string `json:"custom_source_dir"` // 自定义源目录（空 = 自动探测）

	// 守护统计（KV 持久化，面板重启后延续）
	CheckCount   int64  `json:"check_count"`   // 累计监控周期数
	RecoverCount int64  `json:"recover_count"` // 累计成功恢复次数（检出异常后本周期恢复正常）
	LastCheck    string `json:"last_check"`    // 最近检查时间（空表示尚无记录）
	LastRecover  string `json:"last_recover"`  // 最近成功恢复时间（空表示尚未发生）
}

// GetStatus 返回守护状态（任何环境都可调用；不支持时 Available=false）。
func GetStatus() *Status {
	custom := getCustom()
	st := &Status{
		Available:       Available(),
		Initialized:     configExists(),
		Enabled:         enabledFlag(),
		Running:         loopRunning(),
		Interval:        intervalFromConfig(),
		Service:         effectiveService(custom),
		CustomService:   custom.Service,
		CustomSourceDir: custom.SourceDir,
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

// disableLegacyUnit 清理旧版本残留的独立 ssh-guardian systemd 服务（幂等）：
// 旧实现的单元 ExecStart 指向面板二进制，残留时会在面板重启后被 systemd
// 再次拉起造成端口冲突，开启 / 启动恢复时一律顺带清除。
//
// 三个动作的错误都保留并参与结论判定：清理失败时**不能**报告「已清理」，
// 否则日志与系统实际状态相反，排障时会把人往错误方向带（表现为「面板说自己
// 清理过旧服务，但 systemd 里那个单元还在反复拉起」）。
func disableLegacyUnit() {
	if !sshguardlib.IsServiceRegistered() {
		return
	}
	stopErr := sshguardlib.StopSSHGuardianService()
	disableErr := sshguardlib.DisableSSHGuardianService()
	var removeErr error
	if svc, err := glsm.NewService(`ssh-guardian`, ``, ``, ``); err != nil {
		removeErr = err
	} else if svc != nil {
		removeErr = svc.RemoveService()
	}
	if stopErr != nil || disableErr != nil || removeErr != nil {
		logger.SSHGuardianWarn(`清理旧版本残留的 ssh-guardian 服务未完全成功`,
			zap.NamedError(`stop_error`, stopErr),
			zap.NamedError(`disable_error`, disableErr),
			zap.NamedError(`remove_error`, removeErr))
		return
	}
	logger.SSHGuardianInfo(`已清理旧版本残留的 ssh-guardian systemd 服务`)
}

// 启用 / 参数应用见 enable.go；自定义配置见 custom.go；校验见 validate.go。
