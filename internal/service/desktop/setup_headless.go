// setup_headless.go 无头环境的显示补救：机器没有显示设备（云服务器 / 无 GPU
// 的虚拟机）时，Xorg 反复拉起失败，/tmp/.X11-unix/X0 永远不出现——lightdm
// 「启用成功」但远程桌面拿不到会话。
//
// 标准解法是 dummy 虚拟显卡：安装 xserver-xorg-video-dummy 系列驱动并在
// /etc/X11/xorg.conf.d 写一个虚拟屏幕配置（1920x1080），Xorg 即可在无设备
// 状态下起一个虚拟 :0，lightdm 登录界面与桌面会话都渲染在这个虚拟屏幕上，
// x11vnc 采集一切正常。
//
// 触发时机（见 setup_task.go stepEnableServices）：enable lightdm 后首次
// 等待（30s）未见 X0 socket——有显示设备的机器 Xorg 数秒内就绪，30s 未就绪
// 基本可判定无头。补救只在此时进行，不会打扰显示正常的机器。
package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// dummy 相关常量：conf 放 xorg.conf.d（发行版标准的管理员配置目录，主配置
// 之后加载）；文件名带 gopanel 前缀便于识别，删除并重启 lightdm 即恢复原状。
const (
	dummyXorgConfDir  = `/etc/X11/xorg.conf.d`
	dummyXorgConfFile = dummyXorgConfDir + `/10-gopanel-dummy.conf`
	dummyDisplayModes = `1920x1080`
)

// remedyHeadlessDisplay 无头环境补救全流程：装 dummy 驱动 → 补 greeter（脚本
// 侧为可选包，缺它时 lightdm 无法进入登录界面）→ 写虚拟屏幕配置 → 重启
// lightdm。任何一步失败都返回错误（步骤据此判失败，任务红显原因），
// 调用方不再二次等待超过 30s——Xorg 加载 dummy 配置数秒内即可就绪。
func remedyHeadlessDisplay(ctx context.Context, r *tasksvc.Runner) error {
	if err := installDummyDriver(ctx, r); err != nil {
		return err
	}
	if err := ensureGreeter(ctx, r); err != nil {
		return err
	}
	if err := writeDummyXorgConf(dummyXorgConfFile, dummyDisplayModes); err != nil {
		return err
	}
	r.Logf(`已写入虚拟显示配置 %s，重启 lightdm 应用`, dummyXorgConfFile)
	return runSystemctl(ctx, r, `restart`, `lightdm`)
}

// ensureGreeter lightdm 没有可用的 greeter（登录界面）时补装
// lightdm-gtk-greeter（脚本把它列为可选包，源不可用时会被跳过，导致 lightdm
// 无法进入登录会话）。各发行版包名一致。已安装（PATH 可见）时跳过。
func ensureGreeter(ctx context.Context, r *tasksvc.Runner) error {
	if lookPathOK(`lightdm-gtk-greeter`) {
		r.Logf(`✓ greeter 已存在（lightdm-gtk-greeter），跳过安装`)
		return nil
	}
	argv := greeterInstallArgv(firstPackageManager())
	if argv == nil {
		r.Logf(`⚠ 未识别出包管理器，无法自动补装 greeter（lightdm 可能无法进入登录界面）`)
		return nil
	}
	r.Logf(`→ 未检测到 greeter，补装 lightdm-gtk-greeter`)
	return r.RunStreamed(ctx, argv, nil)
}

// greeterInstallArgv 各包管理器的 greeter 补装命令（包名跨发行版一致）；
// 未知包管理器返回 nil。
func greeterInstallArgv(pm string) []string {
	switch pm {
	case `apt-get`:
		return []string{
			`env`, `DEBIAN_FRONTEND=noninteractive`,
			`apt-get`, `install`, `-y`, `lightdm-gtk-greeter`,
		}
	case `dnf`, `yum`:
		return []string{pm, `install`, `-y`, `lightdm-gtk-greeter`}
	case `zypper`:
		return []string{
			`zypper`, `--non-interactive`, `install`, `-y`, `lightdm-gtk-greeter`,
		}
	case `pacman`:
		return []string{`pacman`, `-S`, `--noconfirm`, `--needed`, `lightdm-gtk-greeter`}
	default:
		return nil
	}
}

// installDummyDriver 按本机包管理器安装 dummy 虚拟显卡驱动（exec 逐参传递，
// 不经 shell 分词；apt 需要 noninteractive 避免 debconf 交互卡死任务）。
func installDummyDriver(ctx context.Context, r *tasksvc.Runner) error {
	argv := dummyInstallArgv(firstPackageManager())
	if argv == nil {
		return fmt.Errorf(`未识别出可用的包管理器，无法自动安装 dummy 虚拟显卡驱动：` +
			`请手动安装（Debian 系 xserver-xorg-video-dummy / 其它 xf86-video-dummy）后重新执行快捷配置`)
	}
	return r.RunStreamed(ctx, argv, nil)
}

// dummyInstallArgv 各包管理器的 dummy 驱动安装命令（exec 逐参形态）；未知
// 包管理器返回 nil，由调用方报错。
func dummyInstallArgv(pm string) []string {
	switch pm {
	case `apt-get`:
		return []string{
			`env`, `DEBIAN_FRONTEND=noninteractive`,
			`apt-get`, `install`, `-y`, `xserver-xorg-video-dummy`,
		}
	case `dnf`, `yum`:
		return []string{pm, `install`, `-y`, `xorg-x11-drv-dummy`}
	case `zypper`:
		return []string{
			`zypper`, `--non-interactive`, `install`, `-y`, `xf86-video-dummy`,
		}
	case `pacman`:
		return []string{
			`pacman`, `-S`, `--noconfirm`, `--needed`, `xf86-video-dummy`,
		}
	default:
		return nil
	}
}

// dummyXorgConf 虚拟屏幕配置内容：Device 强制 dummy 驱动，Screen 提供
// 1920x1080@24bit 的虚拟画布（x11vnc 采集该画布）。
func dummyXorgConf(modes string) string {
	return `# 由 GoPanel 写入（远程桌面快捷配置）：无头环境的 dummy 虚拟显示。
# 删除本文件并重启 lightdm 即恢复显卡默认配置。
Section "Device"
    Identifier "Configured Video Device"
    Driver     "dummy"
    VideoRam   256000
EndSection

Section "Monitor"
    Identifier "Configured Monitor"
    HorizSync  30-80
    VertRefresh 50-75
    Modeline   "` + modes + `" 148.50 1920 2448 2492 2640 1080 1084 1089 1125 +hsync +vsync
EndSection

Section "Screen"
    Identifier  "Default Screen"
    Monitor     "Configured Monitor"
    Device      "Configured Video Device"
    DefaultDepth 24
    SubSection "Display"
        Depth  24
        Modes  "` + modes + `"
    EndSubSection
EndSection
`
}

// writeDummyXorgConf 落盘虚拟显示配置（目录 0750 / 文件 0600：Xorg 以 root
// 运行可读，其它用户无需访问）。重复执行覆盖同内容，幂等。
func writeDummyXorgConf(path, modes string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf(`创建 X11 配置目录失败: %w`, err)
	}
	// #nosec G304 -- 路径为固定的 xorg.conf.d 常量路径（测试传入临时路径）
	if err := os.WriteFile(path, []byte(dummyXorgConf(modes)), 0o600); err != nil {
		return fmt.Errorf(`写入虚拟显示配置失败: %w`, err)
	}
	return nil
}

// displayLogCandidates 显示链路的常见日志路径（存在哪个读哪个；lightdm 的
// X 日志在不同发行版落点不同，逐一尝试）。
var displayLogCandidates = []string{
	`/var/log/lightdm/lightdm.log`,
	`/var/log/lightdm/x-0.log`,
	`/var/log/lightdm/greeter.log`,
	`/var/log/Xorg.0.log`,
	`/var/log/Xorg/:0.log`,
}

// displayLogTail 采集上述日志的尾部（每个文件最多 tailLines 行，总长裁剪），
// 供补救失败时把真实原因直接带回任务错误——远程桌面的 X 启动失败原因几乎
// 都藏在这些文件里，用户无需再手动翻日志。
func displayLogTail() string {
	const tailLines = 12
	var b strings.Builder
	for _, path := range displayLogCandidates {
		data, err := os.ReadFile(path) // #nosec G304 -- 固定日志路径白名单
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		if len(lines) > tailLines {
			lines = lines[len(lines)-tailLines:]
		}
		b.WriteString(`── ` + path + ` ──\n`)
		b.WriteString(strings.Join(lines, "\n"))
		b.WriteString("\n")
	}
	out := b.String()
	if strings.Compare(out, ``) == 0 {
		return `（未找到 lightdm / Xorg 日志文件）`
	}
	const maxLen = 2400
	if len(out) > maxLen { // runes 裁剪避免中文截半
		runes := []rune(out)
		if len(runes) > maxLen {
			out = string(runes[:maxLen]) + "\n…（已截断）"
		}
	}
	return out
}
