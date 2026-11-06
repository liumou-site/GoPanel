// setup_cmd.go 一键配置命令构造的单一事实来源。
//
// 确认弹窗（plan 接口）与后台安装任务共用同一份命令清单，避免「弹窗里说的」
// 和「实际跑的」不一致。所有命令均为 Debian / Ubuntu 的 apt 体系，
// 非 apt 发行版在 plan 阶段就被拒绝，不会走到这里。
package desktop

// 一键配置涉及的系统包（Debian / Ubuntu 官方源均提供）。
//
// 注意：guacd 不在本清单内 —— 协议网关改为引导用户到「应用商店」安装
// （商店 guacd 应用，容器化部署、版本可控），这里只负责桌面与采集端。
const (
	pkgDesktop = `xorg lightdm xfce4 xfce4-terminal x11-xserver-utils`
	pkgX11VNC  = `x11vnc`
)

// setupEnv 非交互安装的环境变量（避免 keyboard-configuration / tzdata / lightdm
// 等软件包的交互式 debconf 弹窗卡死后台任务）。
var setupEnv = []string{`DEBIAN_FRONTEND=noninteractive`}

// setupAptInstall 组装 apt-get install 的 argv。
//
// --force-confold 保留已存在的配置文件（避免交互式询问），
// --no-install-recommends 抑制桌面环境带进来的海量推荐包（体积与攻击面双降）。
func setupAptInstall(pkgs string) []string {
	return []string{
		`apt-get`, `install`, `-y`,
		`-o`, `Dpkg::Options::=--force-confold`,
		`--no-install-recommends`, pkgs,
	}
}

// setupCmd 一个可展示、可执行的安装命令单元。
type setupCmd struct {
	Title   string   // 步骤标题（任务进度展示）
	Key     string   // 关联组件 key（空表示通用步骤，如 apt update）
	Argv    []string // 实际执行命令（exec 按 PATH 解析）
	Display string   // 页面展示的命令行（与 Argv 语义一致）
	Weight  int      // 体积估计（MB），仅桌面环境较大
}

// desktopSetupCmds 返回快捷配置全量命令序列（plan 与 task 共用同一份）。
func desktopSetupCmds() []setupCmd {
	return []setupCmd{
		{
			Title:   `更新软件源索引`,
			Argv:    []string{`apt-get`, `update`},
			Display: `apt-get update`,
		},
		{
			Title:   `安装 X11 图形桌面`,
			Key:     `x11_desktop`,
			Weight:  700,
			Argv:    setupAptInstall(pkgDesktop),
			Display: `apt-get install -y -o Dpkg::Options::=--force-confold --no-install-recommends ` + pkgDesktop,
		},
		{
			Title:   `安装屏幕采集端 x11vnc`,
			Key:     `x11vnc`,
			Argv:    setupAptInstall(pkgX11VNC),
			Display: `apt-get install -y --no-install-recommends ` + pkgX11VNC,
		},
	}
}
