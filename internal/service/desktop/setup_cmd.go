// setup_cmd.go 一键配置命令构造的单一事实来源。
//
// 确认弹窗（plan 接口）与后台安装任务共用同一份命令口径，避免「弹窗里说的」
// 和「实际跑的」不一致。安装动作是面板内嵌的多发行版适配脚本
// （scripts/desktop-setup-x11.sh，go:embed 随二进制交付）：plan 展示脚本调用
// 口径，任务落盘后 bash 执行 —— 发行版判定 / 包名映射 / EPEL 引导 / 幂等跳过
// 都收口在脚本里，Go 侧不再维护 apt 命令清单（单发行版时代的手拼 argv 已由
// 脚本的同口径安装取代，脚本同样逐包成参、不经 shell 分词）。
package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/scripts"
)

// setupScriptKind 快捷配置执行的适配脚本类型（X11 会话链路）。Wayland 会话的
// 采集端与约束完全不同（wlroots / KDE 栈 + wayvnc / krfb），不在快捷配置
// 范围，适配脚本仍只提供下载（离线环境手动执行）。
const setupScriptKind = `x11`

// setupScriptFlags 面板代执行适配脚本的参数：
//   - -y：跳过交互确认（后台任务无法应答确认提问）；
//   - --no-services：systemd 配置由任务的「启用系统服务」步骤负责（含显示
//     :0 就绪等待与 guacd 端口等待），脚本只管装包，避免两侧重复 enable；
//   - --no-guacd-check：guacd 校验由任务的「校验 guacd 网关」步骤负责（能
//     区分宿主机二进制 / 商店容器两种形态并 systemd 启用），脚本内置校验只认
//     127.0.0.1:4822，会把「尚未配置」误判为致命缺项使任务提前失败。
var setupScriptFlags = []string{`-y`, `--no-services`, `--no-guacd-check`}

// desktopSetupScriptDisplay 脚本步骤的展示口径（plan 组件命令与任务日志共用；
// 不含落盘临时路径，路径只在任务日志的实际执行行出现）。
var desktopSetupScriptDisplay = `bash ` + scripts.FileX11 + ` ` +
	strings.Join(setupScriptFlags, ` `) +
	`（多发行版自适应：apt / dnf / yum / zypper / pacman）`

// desktopSetupScriptArgv 落盘脚本后的执行 argv：显式以 bash 执行（脚本用到
// 数组等 bash 特性，不依赖执行位与解释器解析）。
func desktopSetupScriptArgv(path string) []string {
	argv := make([]string, 0, 2+len(setupScriptFlags))
	argv = append(argv, `bash`, path)
	return append(argv, setupScriptFlags...)
}

// materializeSetupScript 把内嵌适配脚本写到独立临时目录（文件 0700：脚本含
// 安装动作，不对其它用户开放），返回脚本路径与清理函数（整目录删除）。目录内
// 保持原文件名，任务日志里的脚本报错行与仓库脚本对得上。
func materializeSetupScript() (path string, cleanup func(), err error) {
	_, content, err := scripts.SetupScript(setupScriptKind)
	if err != nil {
		return ``, nil, fmt.Errorf(`取出内嵌适配脚本失败：%w`, err)
	}
	dir, err := os.MkdirTemp(``, `gopanel-desktop-setup-`)
	if err != nil {
		return ``, nil, fmt.Errorf(`创建适配脚本临时目录失败：%w`, err)
	}
	path = filepath.Join(dir, scripts.FileX11)
	if err = os.WriteFile(path, []byte(content), 0o700); err != nil { // #nosec G306 -- 0700 仅属主可执行，脚本含安装动作
		_ = os.RemoveAll(dir)
		return ``, nil, fmt.Errorf(`写入适配脚本失败：%w`, err)
	}
	return path, func() { _ = os.RemoveAll(dir) }, nil
}
