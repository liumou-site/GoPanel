// upgrade.go 命令行更新检查与升级（-upgrade）。
//
// 用法：
//
//	GoPanel -upgrade              # 检查更新并下载升级包（已最新则什么都不做）
//	GoPanel -upgrade=check        # 只检查、不下载（=off / =dry-run 同义）
//	GoPanel -upgrade=unignore     # 取消忽略版本后检查并下载（忽略了新版本时用）
//	GoPanel -upgrade=force        # 强制重装当前通道最新发布（跳过版本比较与忽略清单）
//	GoPanel -upgrade=cancel       # 取消待生效的升级包，回到当前版本
//
// 存在意义：自动检查更新原本只在网页端实现（后台定时 + 升级页），
// 脚本 / 没有后台权限的运维无法从网页端完成同一件事。本文件是这条出口：
// 先打印一行面向人的结论，再打印 `键=值` 明细供脚本解析（顺序固定），
// 退出码区分四种结局：
//
//	0 已是最新
//	10 已下载升级包（待重启生效）
//	20 有新版本但未下载（只检查 / 需要手动下载 / 已被忽略）
//	1 检查失败或下载失败（stderr 给出原因）
//
// 检查不需要数据库：升级配置全部来自环境变量与构建期注入（internal/service/upgrade），
// 与 -version 同属「不依赖配置/数据库」的类别，因此放在配置加载分支之前。
// 下载会写「程序同目录」的 GoPanel.update（升级链路的既有约定，见 service/upgrade）。
package app

import (
	"fmt"
	"os"
	"strings"
	"time"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
	upgradesvc "cnb.cool/liumou178/GoPanel/internal/service/upgrade"
)

// 命令行升级相关的环境变量
const (
	envUpgradeFlag      = "GOPANEL_UPGRADE"
	envUpgradeCheckFlag = "GOPANEL_UPGRADE_CHECK"
)

// -upgrade 的四种动作
const (
	upgradeActionInstall  = `install`  // 检查 + 下载（缺省）
	upgradeActionCheck    = `check`    // 只检查
	upgradeActionCancel   = `cancel`   // 取消待生效的升级包
	upgradeActionUnignore = `unignore` // 取消忽略版本后检查 + 下载
	upgradeActionForce    = `force`    // 强制重装当前通道最新发布
)

// 退出码（见文件头说明；10 / 20 是「正常但状态不同」，便于脚本分支）
const (
	exitUpgradeLatest   = 0
	exitUpgradeFailed   = 1
	exitUpgradeReady    = 10
	exitUpgradeDeferred = 20
)

// upgradeOptions -upgrade 的最终生效选项
type upgradeOptions struct {
	action string // install / check / cancel
}

// upgradeNotRequested 未请求命令行升级时的取值（action 为空即不进入本分支）
var upgradeNotRequested = upgradeOptions{action: ``}

// upgradeOptionsOf 解析 -upgrade 的取值：
//
//	空 / on / true / yes / install → install（检查 + 下载）
//	check / dry-run / no / off     → check（只检查）
//	unignore                       → unignore（取消忽略后检查 + 下载）
//	force / reinstall              → force（强制重装当前通道最新发布）
//	cancel / abort                 → cancel（取消待生效升级包）
//
// 值前面的横线一律忽略，因此 -upgrade=--check 这类写法也识别
func upgradeOptionsOf(value string) (upgradeOptions, error) {
	switch strings.ToLower(strings.TrimLeft(strings.TrimSpace(value), `-`)) {
	case ``, `1`, `on`, `true`, `yes`, `y`, `enable`, `enabled`, `install`:
		return upgradeOptions{action: upgradeActionInstall}, nil
	case `0`, `off`, `false`, `no`, `n`, `check`, `dry-run`, `dryrun`, `test`:
		return upgradeOptions{action: upgradeActionCheck}, nil
	case `unignore`, `unignored`, `ignore-clear`:
		return upgradeOptions{action: upgradeActionUnignore}, nil
	case `force`, `reinstall`, `f`:
		return upgradeOptions{action: upgradeActionForce}, nil
	case `cancel`, `abort`, `clear`:
		return upgradeOptions{action: upgradeActionCancel}, nil
	}
	return upgradeOptions{}, fmt.Errorf("无法识别的 -upgrade 取值 %q（可选：留空=检查并下载 / check=只检查 / unignore=取消忽略并升级 / force=强制重装最新发布 / cancel=取消待生效升级包）", value)
}

// upgradeFromEnv 读取环境变量入口（GOPANEL_UPGRADE 取值，
// GOPANEL_UPGRADE_CHECK=on 等价 -upgrade=check）。
func upgradeFromEnv() (upgradeOptions, error) {
	value := firstEnv(envUpgradeFlag)
	switch {
	case strings.Compare(value, ``) != 0 && !EnvBoolValue(value):
		return upgradeOptionsOf(value)
	case strings.Compare(value, ``) != 0 || envBool(envUpgradeCheckFlag):
		// GOPANEL_UPGRADE=1 / on 或仅 GOPANEL_UPGRADE_CHECK=on：默认动作
		if envBool(envUpgradeCheckFlag) {
			return upgradeOptions{action: upgradeActionCheck}, nil
		}
		return upgradeOptions{action: upgradeActionInstall}, nil
	}
	return upgradeNotRequested, nil
}

// upgradeOptionsFor 合并命令行与环境变量来源（命令行优先：显式出现在
// 命令行上时忽略环境变量）。未请求时返回 action 为空的选项。
func upgradeOptionsFor(cli Options) (upgradeOptions, error) {
	if cli.UpgradeSet {
		return upgradeOptionsOf(cli.Upgrade)
	}
	return upgradeFromEnv()
}

// runUpgradeCommand 执行命令行更新检查 / 升级，返回退出码。
// 刻意不读配置文件、不连数据库：升级扫描的是**程序自身目录**的待替换文件，
// 配置目录 / 数据库都与之无关（没有配置文件也能查更新）。
func runUpgradeCommand(opts upgradeOptions) int {
	svc := upgradesvc.UpgradeSvc
	switch opts.action {
	case upgradeActionCancel:
		return runUpgradeCancel(svc)
	case upgradeActionUnignore:
		return runUpgradeUnignore(svc)
	case upgradeActionForce:
		return runUpgradeForce(svc)
	case upgradeActionCheck:
		return runUpgradeCheck(svc)
	}
	return runUpgradeInstall(svc)
}

// runUpgradeCheck 只检查更新，不下载升级包
func runUpgradeCheck(svc *upgradesvc.Service) int {
	info := svc.Check()
	printUpgradeInfo(info, false, nil)
	return upgradeExitCode(info, false)
}

// runUpgradeInstall 检查 + 下载升级包（install 与 unignore 共用的主流程）
func runUpgradeInstall(svc *upgradesvc.Service) int {
	info, enqueued, err := svc.CheckAndDownload(upgradedata.RecordSourceCLI)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[升级] 下载升级包失败: %v\n", err)
		printUpgradeInfo(info, false, err)
		return exitUpgradeFailed
	}
	printUpgradeInfo(info, enqueued, nil)
	return upgradeExitCode(info, enqueued)
}

// runUpgradeUnignore 取消忽略全部被忽略的版本，随后走检查 + 下载主流程。
// 忽略记录为空时与普通升级等价（幂等）。忽略清单是配置目录里的
// upgrade_ignore.json，与数据库无关，命令行可直接清除。
func runUpgradeUnignore(svc *upgradesvc.Service) int {
	cleared := svc.IgnoredVersions()
	if err := svc.ClearIgnoreVersion(``); err != nil {
		fmt.Fprintf(os.Stderr, "[升级] 取消忽略失败: %v\n", err)
		return exitUpgradeFailed
	}
	if len(cleared) > 0 {
		_, _ = fmt.Fprintf(os.Stdout, "[升级] 已取消忽略 %d 个版本：%s，继续检查更新\n",
			len(cleared), strings.Join(cleared, `、`))
	} else {
		_, _ = fmt.Fprintln(os.Stdout, "[升级] 当前没有被忽略的版本，继续检查更新")
	}
	return runUpgradeInstall(svc)
}

// runUpgradeForce 强制重装当前通道最新发布（跳过版本比较 / 忽略清单 /
// 降级保护）：升级失败回滚后重装同版本、二进制损坏后恢复等场景的出口。
func runUpgradeForce(svc *upgradesvc.Service) int {
	_, _ = fmt.Fprintln(os.Stdout, "[升级] 强制重装模式：跳过版本比较与忽略清单，直接下载当前通道最新发布")
	info, enqueued, err := svc.CheckAndDownloadForce()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[升级] 强制重装失败: %v\n", err)
		printUpgradeInfo(info, false, err)
		return exitUpgradeFailed
	}
	printUpgradeInfo(info, enqueued, nil)
	return upgradeExitCode(info, enqueued)
}

// runUpgradeCancel 取消待生效的升级包
func runUpgradeCancel(svc *upgradesvc.Service) int {
	if svc.ClearPending() {
		_, _ = fmt.Fprintln(os.Stdout, "[升级] 已删除待替换的升级包，重启面板将继续运行当前版本")
		_, _ = fmt.Fprintln(os.Stdout, "========== 升级状态 ==========")
		_, _ = fmt.Fprintln(os.Stdout, "状态=cancelled")
		_, _ = fmt.Fprintf(os.Stdout, "当前版本=%s\n", svc.Config().Current)
		return exitUpgradeLatest
	}
	_, _ = fmt.Fprintln(os.Stdout, "[升级] 没有待生效的升级包，无需取消")
	_, _ = fmt.Fprintf(os.Stdout, "当前版本=%s\n", svc.Config().Current)
	return exitUpgradeLatest
}

// upgradeExitCode 按检查结果与是否已下载升级包给出退出码
func upgradeExitCode(info upgradedata.Info, enqueued bool) int {
	switch {
	case enqueued:
		return exitUpgradeReady
	case info.HasUpdate:
		// 只检查 / 无可用附件 / 版本被忽略：有新版本但没下载
		return exitUpgradeDeferred
	case strings.Compare(info.LatestVersion, ``) == 0:
		// 检查失败（接口不可达等）：如实报失败
		return exitUpgradeFailed
	}
	return exitUpgradeLatest
}

// printUpgradeInfo 打印检查结果：
// 先给人看的一行结论与推荐动作，再给脚本解析的 `键=值` 明细。
func printUpgradeInfo(info upgradedata.Info, enqueued bool, err error) {
	cfg := upgradesvc.UpgradeSvc.Config()
	_, _ = fmt.Fprintln(os.Stdout, upgradeHeadline(info, enqueued, err))
	_, _ = fmt.Fprintln(os.Stdout, "========== 升级状态 ==========")
	printUpgradeKeyValues(info, cfg)
}

// upgradeHeadline 结论行（面向人，脚本请读键值明细或退出码）
func upgradeHeadline(info upgradedata.Info, enqueued bool, err error) string {
	switch {
	case err != nil:
		return "[升级] 升级包下载失败，当前版本不受影响：" + err.Error()
	case enqueued:
		return "[升级] 升级包已下载完成（v" + info.LatestVersion + "）。" +
			"重启面板即自动替换生效：gopanel -service restart"
	case info.HasUpdate && info.Ignored:
		return "[升级] 新版本 v" + info.LatestVersion + " 已被忽略，未下载。取消忽略并升级：gopanel -upgrade=unignore"
	case info.HasUpdate && strings.Compare(info.DownloadURL, ``) == 0:
		return "[升级] 发现新版本 v" + info.LatestVersion + "，但当前部署方式没有可用的发布附件，请到发布页手动下载"
	case info.HasUpdate:
		return "[升级] 发现新版本 v" + info.LatestVersion + "（本次只检查，未下载）"
	case strings.Compare(info.LatestVersion, ``) == 0:
		return "[升级] 检查更新失败：" + info.Message
	default:
		return "[升级] 当前已是最新版本（v" + info.CurrentVersion + "）"
	}
}

// printUpgradeKeyValues 输出 `键=值` 明细（供脚本 grep / eval；顺序固定）
func printUpgradeKeyValues(info upgradedata.Info, cfg upgradesvc.Config) {
	_, _ = fmt.Fprintf(os.Stdout, "当前版本=%s\n", info.CurrentVersion)
	_, _ = fmt.Fprintf(os.Stdout, "最新版本=%s\n", info.LatestVersion)
	_, _ = fmt.Fprintf(os.Stdout, "有新版本=%s\n", boolText(info.HasUpdate))
	_, _ = fmt.Fprintf(os.Stdout, "已被忽略=%s\n", boolText(info.Ignored))
	_, _ = fmt.Fprintf(os.Stdout, "更新通道=%s\n", info.Channel)
	_, _ = fmt.Fprintf(os.Stdout, "更新方式=%s\n", info.Method)
	if strings.Compare(info.AssetName, ``) != 0 {
		_, _ = fmt.Fprintf(os.Stdout, "附件名称=%s\n", info.AssetName)
	}
	if strings.Compare(info.DownloadURL, ``) != 0 {
		_, _ = fmt.Fprintf(os.Stdout, "下载地址=%s\n", info.DownloadURL)
	}
	if strings.Compare(info.ReleaseURL, ``) != 0 {
		_, _ = fmt.Fprintf(os.Stdout, "发布页面=%s\n", info.ReleaseURL)
	}
	if info.CheckedAt > 0 {
		_, _ = fmt.Fprintf(os.Stdout, "检查时间=%s\n", formatUnixLocal(info.CheckedAt))
	}
	if strings.Compare(cfg.BuildCommit, ``) != 0 {
		_, _ = fmt.Fprintf(os.Stdout, "当前提交=%s\n", cfg.BuildCommit)
	}
	if strings.Compare(info.Method, upgradesvc.MethodBinary) != 0 {
		_, _ = fmt.Fprintln(os.Stdout, "提示=当前平台 / 部署方式不支持在线升级，请到发布页手动下载")
	}
	_, _ = fmt.Fprintf(os.Stdout, "提示=%s\n", info.Message)
}

// boolText bool → 中文真值文本
func boolText(value bool) string {
	if value {
		return `是`
	}
	return `否`
}

// formatUnixLocal unix 秒 → 本地时区可读时间
func formatUnixLocal(seconds int64) string {
	return time.Unix(seconds, 0).Format(`2006-01-02 15:04:05`)
}
