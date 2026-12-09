// enable.go 守护的开启 / 关闭 / 重启与「自定义服务 + 源目录」的应用。
//
// 参数应用链路：严格校验（validate.go）→ 重建库配置（参数变化时）→ 库
// InitConfig 落盘 config.toml → 复核库最终采用的源目录（防止库在系统包
// 安装模式下强制改写为 /etc/ssh 而静默失效）→ 面板侧自定义配置入 KV。
// 服务名不写进库配置（库无该字段），由监控循环按面板配置接管（loop.go）。
package sshguard

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	sshguardlib "cnb.cool/liuyi178/ssh-guardian/model"
	"go.uber.org/zap"

	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// EnableParams 守护启用 / 重启参数（自定义项留空表示按环境自动探测）。
type EnableParams struct {
	Interval  int    // 检测间隔（秒），<=0 取默认值
	Service   string // 自定义 SSH 服务名（systemd 单元名，可带 .service）
	SourceDir string // 自定义 SSH 配置源目录（绝对路径）
}

// Enable 开启守护：校验自定义项、写库配置、（服务名）落面板配置并启动监控循环。
func Enable(p EnableParams) error {
	if !Available() {
		return ErrUnavailable
	}
	injectLogHandler() // 先注入库日志，InitConfig / 监控周期的明细均被面板日志系统接管
	if err := applyParams(p); err != nil {
		return err
	}
	if err := setEnabledFlag(true); err != nil {
		return fmt.Errorf(`保存守护开关失败: %w`, err)
	}
	return startLoop()
}

// Apply 应用新的自定义配置并重启监控循环（守护已开启时使用）。
func Apply(p EnableParams) error {
	if !Available() {
		return ErrUnavailable
	}
	if !enabledFlag() {
		return ErrNotEnabled
	}
	if err := applyParams(p); err != nil {
		return err
	}
	stopLoop()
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
	return nil
}

// applyParams 校验自定义项并落盘守护配置（Enable / Apply 共用）。
func applyParams(p EnableParams) error {
	custom := &CustomConfig{
		Service:   NormalizeServiceName(p.Service),
		SourceDir: strings.TrimSpace(p.SourceDir),
	}
	if err := ValidateCustom(custom.Service, custom.SourceDir); err != nil {
		return err
	}
	interval := p.Interval
	if interval <= 0 {
		interval = defaultInterval
	}
	source := resolveSSHSource(custom)
	port := resolveSSHPort(custom)
	rebuildConfig(source, port, interval)
	if err := sshguardlib.InitConfig(sshguardlib.InitConfigParams{
		Source: source,
		Target: defaultBackupDir,
		Port:   port,
		Sec:    interval,
		China:  true,
	}); err != nil {
		return fmt.Errorf(`初始化 SSH 守护失败: %w`, err)
	}
	if strings.Compare(custom.SourceDir, ``) != 0 {
		if err := verifySourceApplied(custom.SourceDir); err != nil {
			return err
		}
	}
	if err := saveCustom(custom); err != nil {
		return fmt.Errorf(`保存守护自定义配置失败: %w`, err)
	}
	return nil
}

// rebuildConfig 参数与现有守护配置不一致时删除旧 config.toml。
// 库在编译安装模式下对已存在的配置文件直接跳过（Init=false，见库 conf.go），
// 不删则自定义源目录 / 端口 / 间隔的改动静默不生效。
func rebuildConfig(source string, port, interval int) {
	if !configExists() {
		return
	}
	cfg := loadConfigSafe()
	if cfg != nil &&
		strings.Compare(cleanPath(cfg.Paths.Source), cleanPath(source)) == 0 &&
		cfg.Service.ListenPort == port &&
		cfg.Service.Interval == interval {
		return
	}
	if err := os.Remove(guardianConfigFile); err != nil {
		logger.Warn(`删除旧守护配置失败`, zap.String(`file`, guardianConfigFile), zap.Error(err))
		return
	}
	logger.SSHGuardianInfo(`守护参数已变更，重建配置文件`, zap.String(`source`, source))
}

// verifySourceApplied 复核库最终采用的源目录是否为我们传入的值。
// 库在判定为系统包安装时会强制改写为 /etc/ssh：自定义目录此时无法生效，
// 必须明确报错，而不是让守护按另一份配置空转。
func verifySourceApplied(want string) error {
	cfg, err := sshguardlib.LoadConfig(guardianConfigFile)
	if err != nil || cfg == nil {
		return fmt.Errorf(`%w: 读取守护配置失败，无法确认源目录是否生效: %v`, ErrInvalidConfig, err)
	}
	got := strings.TrimSpace(cfg.Paths.Source)
	if strings.Compare(cleanPath(got), cleanPath(want)) != 0 {
		return fmt.Errorf(`%w: 自定义源目录未生效 —— 库将源目录判定为 %s（当前环境被识别为系统包安装）。`+
			`请改用 /etc/ssh，或确认 sshd 确实从 %s 目录运行`, ErrInvalidConfig, got, want)
	}
	return nil
}

// Logs 返回守护模块最近日志（环形缓冲，最多保留 loopLogMax 条）。
func Logs(lines int) (string, error) {
	if lines <= 0 || lines > 1000 {
		lines = 100
	}
	return loopLogs(lines), nil
}

// resolveSSHSource 解析 SSH 配置源目录：自定义优先（已校验），否则取
// sshd_config 实际所在目录（库可能改写为 /etc/ssh，由 verifySourceApplied 兜底）。
func resolveSSHSource(custom *CustomConfig) string {
	if custom != nil && strings.Compare(custom.SourceDir, ``) != 0 {
		return cleanPath(custom.SourceDir)
	}
	if cfg := strings.TrimSpace(sshs.SSHManagerSvc.ConfigPath()); strings.Compare(cfg, ``) != 0 {
		return dirOf(cfg)
	}
	return `/etc/ssh`
}

// resolveSSHPort 解析 sshd 监听端口：自定义源目录时优先从该目录下的
// sshd_config 读取（避免与面板自动探测的路径不一致），否则用面板探测结果，
// 最后回退 22。
func resolveSSHPort(custom *CustomConfig) int {
	if custom != nil && strings.Compare(custom.SourceDir, ``) != 0 {
		if port := portFromSourceDir(custom.SourceDir); port > 0 {
			return port
		}
	}
	if status := sshs.SSHStatus(); status != nil {
		if parsed, err := strconv.Atoi(strings.TrimSpace(status.Port)); err == nil && parsed > 0 && parsed < 65536 {
			return parsed
		}
	}
	return defaultSSHPort
}

// portFromSourceDir 从自定义源目录下的 sshd_config 解析首个 Port 指令（无则 0）。
func portFromSourceDir(dir string) int {
	files := []string{
		joinPath(dir, `sshd_config`),        // 配置目录形态
		joinPath(dir, `etc`, `sshd_config`), // 编译安装前缀形态
	}
	for _, file := range files {
		if port := firstPortFromFile(file); port > 0 {
			return port
		}
	}
	return 0
}

// firstPortFromFile 读取文件中首个未注释的 Port 指令（无 / 非法返回 0）。
func firstPortFromFile(path string) int {
	f, err := os.Open(vPath(path)) // #nosec G304 -- 路径来自已校验的自定义源目录
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], `Port`) {
			continue
		}
		if n, err := strconv.Atoi(fields[1]); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return 0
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
