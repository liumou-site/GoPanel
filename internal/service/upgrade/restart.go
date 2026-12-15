// restart.go 面板重启入口：让已下载的升级包在进程重启后生效。
//
// 升级生效链路（服务已安装 / 已运行环境的适配核心）：
//  1. 面板内重启（POST /upgrade/restart）：先把待替换升级包落盘替换
//     （ApplyPending），再 exec 新程序映像 —— 一次操作完成升级，无需二次重启；
//  2. 外部重启（systemctl restart gopanel 等）：启动编排最早期调用
//     ApplyPendingAndRestart，替换完成后原地 exec 加载新映像 ——
//     同样一次重启即生效，旧版本不会多跑一轮。
//
// exec（syscall.Exec）替换进程映像但不产生「进程退出」窗口：进程号不变，
// systemd 不会触发 Restart= 策略，也不需要外部脚本兜底。命令行沿用原 argv
// （保持 -c 等启动参数），环境变量与文件描述符原样继承。
package upgrade

import (
	"errors"
	"os"
	"strings"
	"syscall"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	datashare "cnb.cool/liumou178/GoPanel/internal/service/datashare"
	"go.uber.org/zap"
)

// errRestartUnsupported 当前平台不支持进程内自重启
var errRestartUnsupported = errors.New(`当前平台不支持面板内自重启，请在命令行 / systemd 中重启服务`)

// execSelfHook 进程自重启注入点（测试用；生产为 nil）。参数为要执行的程序路径。
var execSelfHook func(exe string) error

// Restartable 是否支持进程内自重启（仅 Linux 二进制形态）
func (s *Service) Restartable() bool {
	s.init()
	return strings.Compare(s.cfg.GOOS, `linux`) == 0
}

// RestartProcess 原地重启当前进程，返回后函数不再返回调用方。
// 待替换升级包先落盘替换，保证本次重启即运行新版本（而非替换后还要再重启一次）。
// 调用方应先完成 HTTP 响应写出（handler 内延迟触发）。
func RestartProcess() error {
	svc := UpgradeSvc
	if !svc.Restartable() {
		return errRestartUnsupported
	}
	// 升级完成即上报一次（安装统计的「升级次数」当天可见）。放在替换 / exec 之前：
	// exec 后进程映像被换掉，之后再没有机会发出这次上报；同步执行 + 5s 超时，
	// 异步 goroutine 会被 exec 掐断（统计端升级次数不涨的根因，见 boot.go）。
	datashare.ReportUpgrade()
	if target, applied := applyPending(); applied {
		// exec 新映像前派生升级看门狗：新版本起不来时自动回滚到备份版本
		// （见 watchdog.go）。仅 applied 分支派生——回滚互换等普通重启不监控。
		SpawnUpgradeWatchdog()
		// 升级记录：待替换包已被落盘替换，本次重启后生效
		svc.recordApply()
		return execBinary(target)
	}
	// 回滚等场景已自行完成二进制互换：ExecutablePath 是启动时缓存的安装路径，
	// 此时它指向互换后的新内容，按该路径执行即为期望结果
	return execBinary(ExecutablePath())
}

// execBinary 以指定路径替换进程映像（等价于 self-reexec）：
// argv 沿用 os.Args（保留 -c 等启动参数），环境变量与文件描述符原样继承。
// 路径必须是替换前捕获的安装路径 —— 替换是 rename，事后解析 /proc/self/exe
// 会跟随旧 inode 指向备份文件，导致重启回旧版本。
func execBinary(exe string) error {
	if execSelfHook != nil {
		return execSelfHook(exe)
	}
	if strings.Compare(exe, ``) == 0 {
		return errors.New(`无法确定程序路径，重启失败`)
	}
	logger.UpgradeInfo(`面板即将重启`, zap.String(`exe`, exe), zap.Strings(`argv`, os.Args))
	// #nosec G702 G204 -- exe 来自自身可执行文件路径（os.Executable 解析 + 本包内校验：
	// 必须是常规文件、与当前版本同目录且通过 digest 校验），os.Args 是本进程原始
	// 参数；这里没有外部可控输入拼进命令，exec 即「用新二进制原地替换当前进程」。
	if err := syscall.Exec(exe, os.Args, os.Environ()); err != nil {
		logger.UpgradeError(`重启面板失败`, zap.String(`exe`, exe), zap.Error(err))
		return err
	}
	return nil
}
