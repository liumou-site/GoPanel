// command_modes.go 「跑完就退出」的命令行分支编排：版本 / 排障命令 /
// 服务管理 / 更新检查。从 main.go 拆出（单文件行数约束），
// 分支顺序与语义与原内联写法完全一致（顺序本身是设计约束，见各段注释）。
package app

import (
	"fmt"
	"os"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// runCommandModes 处理「跑完就退出」的命令行分支（-version / 排障命令 /
// 服务管理 / 更新检查）并返回是否已处理。
//
// 分支顺序本身就是设计约束（见各段注释），因此抽成函数只为让 run 的语句数
// 保持在 funlen 上限内，顺序与语义与原内联写法完全一致。
func runCommandModes(opts Options, confFile string) (bool, int) {
	if opts.Version || envBool(config.EnvVersion) {
		printVersionInfo()
		return true, 0
	}

	// ---------- 4. 安全访问入口查询 / 重置（-se / -sr，需要读库） ----------
	// 放在版本分支之后、日志初始化之前：本命令只打印「地址」，
	// 不启动服务，也不应因日志目录不可写而失败（排障场景）。
	entryOpts := entryOptionsOf(opts, entryFromEnv())
	if entryRequested(entryOpts) {
		return true, runEntryCommand(confFile, entryOpts)
	}

	// ---------- 4.2 后台密码重置（-rp，需要读库） ----------
	// 同样的排障命令定位：改完密码即退出，不启动服务、不初始化日志
	if passwordRequested(opts) {
		return true, runPasswordCommand(confFile, passwordOptionsOf(opts))
	}

	// ---------- 4.21 宿主机终端安全码重置（-rsc，需要读库） ----------
	// 安全码只存摘要，网页端修改必须验旧码 —— 忘记时只能从这里恢复：
	// 不带值 = 清除（终端回落 IP 白名单），带值 = 直接重置为新安全码
	if terminalSecurityResetRequested(opts) {
		return true, runTerminalSecurityResetCommand(confFile, terminalSecurityResetOptionsOf(opts))
	}

	// ---------- 4.25 节点注册（-node-join / -node-token，需要读库） ----------
	// 在子节点上执行的接入命令，与面板「本机接入」表单写同一份数据。
	// 与 -rp 的差别：失败必须返回非零码——本命令由主节点给出的命令直接调用，
	// 静默成功会让「已接入」的假象一路带到排障现场。
	if opts.NodeJoinInvalid {
		_, _ = fmt.Fprint(os.Stderr, nodeJoinUsage)
		return true, 2
	}
	if nodeJoinRequested(opts) {
		return true, runNodeJoinCommand(confFile, nodeJoinOptionsOf(opts))
	}

	// ---------- 4.3 系统服务管理（-install / -uninstall / -service，基于 glsm） ----------
	// 注册/卸载/启停 gopanel.service：不读配置、不连数据库、不初始化主日志，
	// 在任何环境都能给出明确结果（非 Linux root 时明确报错）。
	// 位置同样关键：排在 logger.Init 与配置加载之前——配置损坏、数据库不可达、
	// 端口已被占用时恰恰最需要卸载/启停能力，不能被启动链路的前置条件绑死。
	// 每一步的结构化日志由 service.log 承接（主 logger 此刻尚未就绪）。
	if opts.Install || opts.Uninstall || strings.Compare(opts.ServiceAct, "") != 0 || opts.ServiceInvalid {
		return true, runServiceCommand(opts)
	}

	// ---------- 4.4 更新检查 / 升级（-upgrade，命令行版「自动检查更新」） ----------
	// 检查不需要数据库（升级配置全部来自环境变量与构建期注入），与 -version 同属
	// 「不依赖配置 / 数据库」的命令；下载会写程序同目录的 GoPanel.update，由下次
	// 启动的 ApplyPendingAndRestart 完成替换。放在服务管理之后、日志初始化之前：
	// 本命令自带 stdout 报告，不要求主日志目录可写。
	if upOpts, err := upgradeOptionsFor(opts); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return true, 1
	} else if strings.Compare(upOpts.action, ``) != 0 {
		return true, runUpgradeCommand(upOpts)
	}

	// 未命中任何命令分支：继续常规服务启动流程
	return false, 0
}
