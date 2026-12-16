// watchdog.go 升级看门狗（辅佐进程）：升级替换重启后监控面板健康状态，
// 新版本无法正常启动时自动回滚到备份版本（GoPanel.bak）。
//
// 背景：升级 = 落盘替换（GoPanel → GoPanel.bak、升级包 → GoPanel）+ 同 PID
// exec 新映像（restart.go）。若新版本启动即失败（坏包 / 不兼容迁移 / 端口被占），
// 面板自身没有机会自救：systemd 按 Restart=on-failure 每 5s 无限重启坏版本。
// 看门狗是 exec 之前派生的独立进程，不随进程映像替换，专职兜底：
//   - 窗口内（默认 180s）面板 HTTP(S) 端口恢复响应 → 看门狗正常退出；
//   - 超时仍未响应 → 互换 GoPanel 与 GoPanel.bak、移除待替换升级包，
//     systemctl restart gopanel 回到上一版本；restart 客户端即使被 cgroup
//     清理打断也无碍——互换在磁盘上已完成，systemd 自身的 Restart 策略
//     会按互换后的旧二进制拉起服务。
//
// 进程形态：
//
//	systemd 环境（生产安装形态）：systemd-run 注册独立 transient 单元
//	（gopanel-upgrade-watchdog-<ts>）——看门狗不在 gopanel.service 的 cgroup
//	里，新版本崩溃循环的按 cgroup 清杀（SIGTERM/SIGKILL）杀不到它，且镜像
//	固定为派生时刻的旧版本二进制；
//	非 systemd / 非 root（前台运行）：回落 setsid 双 fork（派生器毫秒级退出
//	由面板同步 Wait 回收，真看门狗由 init 收养）。
//
// 生命周期闸门（宁可漏保护、不可误回滚）：
//   - 仅在「待替换升级包被真正应用」的 exec 前派生（RestartProcess /
//     ApplyPendingAndRestart 的 applied 分支）；普通重启、回滚互换（互换后
//     exec 的是旧版本）一律不派生；
//   - 备份不存在（无可回滚目标）时不派生；
//   - GOPANEL_UPGRADE_WATCH_DISABLED=1 整体关闭（排查问题的逃生口）；
//   - 仅 Linux 派生（与进程内自重启的平台约束一致）。
package upgrade

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// 看门狗角色标记与环境变量
const (
	// envWatchRole 父进程派生子进程时注入的角色标记
	envWatchRole = `GOPANEL_UPGRADE_WATCH_ROLE`
	// watchRoleSpawner 派生器：立即 setsid 派生真看门狗后退出
	watchRoleSpawner = `spawner`
	// watchRoleWatch 看门狗：健康监控 + 超时回滚
	watchRoleWatch = `watch`
	// envWatchDisabled 看门狗总开关（1/true/on/yes/off/y 关闭派生）
	envWatchDisabled = `GOPANEL_UPGRADE_WATCH_DISABLED`
	// envWatchSeconds 等待面板恢复的健康窗口（秒）
	envWatchSeconds = `GOPANEL_UPGRADE_WATCH_SECONDS`
	// envWatchExe 安装路径（回滚目标）。子进程的 ExecutablePath() 是它自己被
	// exec 的路径（swap 后指向 GoPanel.bak），拼备份路径会得到 .bak.bak，
	// 因此安装路径必须由父进程显式注入（演练实测踩过）。
	envWatchExe = `GOPANEL_UPGRADE_WATCH_EXE`

	// watchDefaultSeconds 默认健康窗口：新版本启动 + 建库迁移 + 监听就绪的富余量
	watchDefaultSeconds = 180
	// watchMinSeconds / watchMaxSeconds 窗口上下限（防止误配出完全不监控的值）
	watchMinSeconds = 30
	watchMaxSeconds = 900
	// watchProbeInterval 健康探测间隔
	watchProbeInterval = 2 * time.Second
	// watchProbeTimeout 单次探测超时
	watchProbeTimeout = 2 * time.Second
	// watchServiceUnit 回滚重启的 systemd 单元（与服务安装的 serviceName 一致）
	watchServiceUnit = `gopanel.service`
)

// SpawnUpgradeWatchdog 派生升级看门狗（失败只告警，不阻断升级重启）。
// 必须在 exec 新映像之前调用。
//
// 派生镜像必须是 **当前运行中的旧版本二进制**（os.Executable 在 swap 后解析到
// GoPanel.bak 的 inode 路径），而不是安装路径 ExecutablePath()——调用点在
// applyPending 之后，安装路径此刻已是新（可能损坏）的二进制，exec 它会静默
// 退出，看门狗根本不会启动（演练实测踩过）。
//
// 派生方式：systemd 环境用 systemd-run 注册独立 transient 单元——看门狗不在
// gopanel.service 的 cgroup 里，新版本崩溃循环的按 cgroup 清杀伤不到它；
// 非 systemd / 非 root 环境回落 setsid 双 fork（前台运行没有 cgroup 清杀问题）。
func SpawnUpgradeWatchdog() {
	if watchDisabledByEnv() || !watchSupported() {
		return
	}
	// 测试二进制（go test 产出的 *.test）一律不派生：applyPending / RestartProcess
	// 的测试会走到这里，而派生出的 *.test 子进程会再次执行整套测试、再次派生 ——
	// 指数级进程洪水（现场：构建机 bxy1 曾被 22576 个 upgrade.test 占满 509GiB
	// 内存，宿主 fork ENOMEM 打爆同机全部流水线）。测试侧的双保险见 main_test.go
	// 的 GOPANEL_UPGRADE_WATCH_DISABLED。
	if os.Args[0] != "" && (strings.HasSuffix(os.Args[0], `.test`) || strings.HasSuffix(os.Args[0], `.test.exe`)) {
		return
	}
	exe := ExecutablePath()
	backup := exe + backupSuffix
	if info, err := os.Stat(backup); err != nil || info.IsDir() || info.Size() <= 0 {
		logger.UpgradeWarn(`升级看门狗未派生：没有可回滚的备份版本`, zap.String(`backup`, backup))
		return
	}
	watchExe, err := os.Executable()
	if err != nil || strings.Compare(strings.TrimSpace(watchExe), ``) == 0 {
		logger.UpgradeWarn(`升级看门狗未派生：无法解析当前运行二进制路径`, zap.Error(err))
		return
	}
	// 注入安装路径（回滚目标）：子进程与 transient 单元的环境里都带上
	_ = os.Setenv(envWatchExe, exe)
	if err := spawnViaSystemdRun(watchExe); err != nil {
		// 非 systemd / 非 root 环境回落 setsid 双 fork；派生器毫秒级退出，同步回收。
		// systemd-run 的失败原因必须留痕：它「静默失败」会让回滚保护凭空消失。
		if spawnErr := spawnDetached(watchExe, watchRoleSpawner); spawnErr != nil {
			logger.UpgradeWarn(`升级看门狗派生失败（本次升级无自动回滚保护）`,
				zap.String(`systemd_run`, err.Error()), zap.Error(spawnErr))
			return
		}
		logger.UpgradeWarn(`systemd-run 派生失败，已回落 setsid 派生（崩溃循环下可能被 cgroup 清杀）`,
			zap.String(`systemd_run`, err.Error()))
	}
	logger.UpgradeInfo(`升级看门狗已派生`,
		zap.Int(`window_seconds`, watchWindowSeconds()), zap.String(`watch_exe`, watchExe))
}

// spawnViaSystemdRun 用 systemd-run 把看门狗注册为独立 transient 服务
// （脱离 gopanel.service 的 cgroup，服务重启 / 崩溃循环清杀不影响它）。
func spawnViaSystemdRun(watchExe string) error {
	unit := fmt.Sprintf(`gopanel-upgrade-watchdog-%d`, time.Now().Unix())
	args := []string{`--unit=` + unit, `--collect`,
		`--setenv=` + envWatchRole + `=` + watchRoleWatch,
		`--setenv=` + envWatchExe + `=` + ExecutablePath()}
	for _, name := range []string{envWatchSeconds, envServerPort, envConfigPath} {
		if v := strings.TrimSpace(os.Getenv(name)); strings.Compare(v, ``) != 0 {
			args = append(args, `--setenv=`+name+`=`+v)
		}
	}
	args = append(args, watchExe)
	// #nosec G204 G702 -- 参数全部来自服务端常量与本机环境变量（GOPANEL_* 口径），
	// 不经过 shell；watchExe 是当前运行二进制的 inode 路径，systemd-run 仅在本机 root 下执行。
	cmd := exec.Command(`systemd-run`, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf(`%v: %s`, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// RunRequestedWatchdog 看门狗模式入口（app 启动最早期调用，早于日志 / 配置 /
// 数据库初始化——新版本起不来时看门狗不依赖任何启动产物）。
// 返回 handled=false 表示非看门狗模式，调用方按常规流程继续启动。
func RunRequestedWatchdog() (handled bool, code int) {
	switch strings.TrimSpace(os.Getenv(envWatchRole)) {
	case watchRoleSpawner:
		// 派生器：以当前运行二进制的 inode 路径再派生真看门狗后立即退出
		// （setsid 回落路径专用；systemd-run 主路径直接以 watch 角色启动）
		watchExe, err := os.Executable()
		if err != nil || strings.Compare(strings.TrimSpace(watchExe), ``) == 0 {
			logger.ServiceError(`升级看门狗派生失败：无法解析当前运行二进制路径`, zap.Error(err))
			return true, 1
		}
		if err := spawnDetached(watchExe, watchRoleWatch); err != nil {
			logger.ServiceError(`升级看门狗派生失败`, zap.Error(err))
			return true, 1
		}
		return true, 0
	case watchRoleWatch:
		// 安装路径（回滚目标）由父进程注入；缺省回落自身 exec 路径的目录推断
		if v := strings.TrimSpace(os.Getenv(envWatchExe)); strings.Compare(v, ``) != 0 {
			installPathOverride = v
		}
		return true, runWatchLoop()
	default:
		return false, 0
	}
}

// spawnDetached 以指定角色 setsid 派生给定二进制（会话分离；标准输出 / 错误置空，
// 看门狗日志走 service.log）。调用方不 Wait：watch 角色由 init 收养回收。
// 仅作为 systemd-run 不可用时的回落路径（前台运行无 cgroup 清杀问题）。
func spawnDetached(watchExe, role string) error {
	if strings.Compare(strings.TrimSpace(watchExe), ``) == 0 {
		return errRestartUnsupported
	}
	// #nosec G204 -- watchExe 是当前运行二进制的 inode 路径（os.Executable 解析），
	// 角色为服务端常量；exec 自身二进制，没有外部可控输入拼进命令
	cmd := exec.Command(watchExe)
	cmd.Env = append(os.Environ(), envWatchRole+`=`+role)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout, cmd.Stderr = nil, nil
	return cmd.Start()
}

// watchDisabledByEnv 读总开关：1/true/on/yes/off/y 均视为关闭（容错常见写法）。
func watchDisabledByEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envWatchDisabled))) {
	case `1`, `true`, `on`, `yes`, `off`, `y`:
		return true
	}
	return false
}

// watchSupported 仅 Linux 派生（与进程内自重启的平台约束一致）。
func watchSupported() bool {
	return strings.Compare(runtime.GOOS, `linux`) == 0
}

// watchWindowSeconds 健康窗口（秒）：环境变量覆盖，缺省 180，钳制在 [30, 900]。
func watchWindowSeconds() int {
	v := strings.TrimSpace(os.Getenv(envWatchSeconds))
	if strings.Compare(v, ``) == 0 {
		return watchDefaultSeconds
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return watchDefaultSeconds
	}
	if n < watchMinSeconds {
		return watchMinSeconds
	}
	if n > watchMaxSeconds {
		return watchMaxSeconds
	}
	return n
}
