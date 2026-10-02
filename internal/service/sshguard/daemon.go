// daemon.go SSH 守护进程模式入口（面板二进制兼任 ssh-guardian 守护程序）。
//
// 上游 ssh-guardian v1.5.3 起，InitConfig 的 InstallPath 留空时不再把调用者
// 复制到固定路径，生成的 ssh-guardian.service 单元 ExecStart 直接使用面板
// 二进制并追加 `-port <N> -lang <zh|en>` 参数。面板据此识别「被守护单元
// 拉起」的场景：启动参数含裸 `-port`，或可执行文件名为 ssh-guardian
// （手动安装 / 上游命令行形态）时，不启动 Web 面板，而是进入守护循环
// （监控 sshd 运行状态 / 端口监听 / 配置完整性，异常自动重启并还原配置）。
//
// 守护模式的日志走库内语言管理器输出到 stdout，由 journald 采集
// （journalctl -u ssh-guardian，即面板「SSH 守护日志」的数据来源），
// 因此这里刻意不初始化面板自身的 zap 日志。
package sshguard

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	sshguard "gitee.com/liumou_site/ssh-guardian/model"
)

// DaemonModeRequested 判断当前进程是否应以守护模式运行（app 启动编排最先调用）。
func DaemonModeRequested(args []string) bool {
	return daemonRequested(os.Args[0], args)
}

// daemonRequested 守护模式判定（exe 单独抽出便于测试）：
//  1. 可执行文件名为 ssh-guardian —— 上游命令行形态或手动复制安装；
//  2. 启动参数含裸 `-port` —— 库生成的守护单元固定携带（面板自身参数
//     约定一律用 `=` 连接，裸 `-port` 不是面板的合法参数，不会误伤）。
func daemonRequested(exe string, args []string) bool {
	if filepath.Base(strings.TrimSpace(exe)) == `ssh-guardian` {
		return true
	}
	for _, a := range args {
		if a == `-port` {
			return true
		}
	}
	return false
}

// parseDaemonArgs 解析守护单元追加的启动参数（-port / -lang，空格分隔；
// 其余参数忽略——配置文件才是守护参数的最终出处）。
func parseDaemonArgs(args []string) (port int, china bool) {
	port, china = defaultSSHPort, true
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case `-port`:
			if i+1 < len(args) {
				if n, err := strconv.Atoi(strings.TrimSpace(args[i+1])); err == nil && n > 0 && n < 65536 {
					port = n
				}
			}
		case `-lang`:
			if i+1 < len(args) && strings.TrimSpace(args[i+1]) == `en` {
				china = false
			}
		}
	}
	return port, china
}

// RunDaemon 进入 SSH 守护循环，返回进程退出码（阻塞至进程被停止）。
//
// 上游 v1.5.4 起 StartParams.CreateService 默认 false 即库模式：守护进程内
// 只跑监控循环，不再尝试创建 / 覆盖 systemd 单元（单元由面板 Enable 阶段
// 经 InitConfig(CreateService=true) 一次性生成）。
//
// 参数取值顺序：命令行 → /etc/ssh-guardian/config.toml（存在时覆盖）；
// 最终库内 Start(UseToml) 还会再读一次配置文件，这里传入的值主要服务
// 「配置文件尚不存在」的首启场景（Start 会按这些参数生成配置后退出，
// systemd 重启即进入正常守护循环）。
func RunDaemon(args []string) int {
	port, china := parseDaemonArgs(args)
	interval := defaultInterval
	source, target := `/etc/ssh`, defaultBackupDir
	if cfg, err := sshguard.LoadConfig(guardianConfigFile); err == nil && cfg != nil {
		if cfg.Service.Interval > 0 {
			interval = cfg.Service.Interval
		}
		if cfg.Service.ListenPort > 0 {
			port = cfg.Service.ListenPort
		}
		if cfg.Paths.Source != `` {
			source = cfg.Paths.Source
		}
		if cfg.Paths.BackupDir != `` {
			target = cfg.Paths.BackupDir
		}
	}
	fmt.Printf("ssh-guardian 守护进程启动（GoPanel 内置）：端口 %d，检测间隔 %d 秒\n", port, interval)
	if err := sshguard.Start(sshguard.StartParams{
		Source:  source,
		Target:  target,
		Port:    port,
		Sec:     interval,
		China:   china,
		UseToml: true,
	}); err != nil {
		fmt.Fprintln(os.Stderr, `ssh-guardian 守护循环异常退出:`, err)
		return 1
	}
	return 0
}
