// uninstall.go 系统服务卸载流程（-uninstall / uninstall）。
//
// 从 service.go 独立成文件的原因：service.go 已接近 .golangci.yml 的
// funlen 上限（300 行），卸载是其中自成一体的一段流程，拆开后各自都留有余量。
//
// 本流程的第一原则：**只做卸载需要的步骤**。
// 卸载命令恰恰在最不该受启动链路牵制的场景下被使用——配置写坏了、库损坏了、
// 端口正被自己占着（面板还在跑）。因此以下动作一律不做，每一条都对应一类
// 曾让 `gopanel uninstall` 完全不可用的现场：
//
//   - 不加载配置文件：配置语法错误 / 文件丢失时仍要能卸载；
//   - 不连接数据库、不执行迁移：库损坏或被占用时仍要能卸载；
//   - 不初始化主日志、不申请监听端口：服务管理整体早于启动链路执行
//     （见 main.go 的分支顺序），日志由 service.log 独立承接。
//
// 卸载只摘掉服务，程序与数据刻意保留（误删无法恢复），
// 但必须如实列出残留项与彻底清除方式，否则用户无从判断是否卸载干净。
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liuyi178/library/glsm"
	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// serviceUninstall 卸载系统服务（-uninstall / uninstall）。
//
// 流程：环境校验 → 停服删 unit → 残留核查 → 清理命令软链 → 列出残留项。
// 幂等：服务本就未安装时按成功处理并说明原因，不抛 systemctl 错误
// （重复执行卸载是常见操作：脚本重试、人工确认后再跑一次）。
func serviceUninstall() int {
	logger.ServiceInfo("开始卸载系统服务",
		zap.String("service", serviceName),
		zap.String("unit", serviceUnitPath),
	)
	if err := checkServiceEnv("-uninstall"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		logger.ServiceError("卸载系统服务失败：环境校验不通过", zap.Error(err))
		return 1
	}
	svc, err := newService()
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化服务失败: %v\n", err)
		logger.ServiceError("卸载系统服务失败：初始化服务实例", zap.Error(err))
		return 1
	}
	if !svc.IsServiceExist() {
		_, _ = fmt.Fprintf(os.Stdout, "服务 %s.service 未安装，无需卸载（已处于卸载状态）\n", serviceName)
		logger.ServiceInfo("服务未安装，跳过卸载",
			zap.String("service", serviceName),
			zap.String("reason", "unit 不存在"),
		)
		removeCommandLink()
		printUninstallResidue()
		return 0
	}
	// RemoveService 内部完成 stop + disable + 删 unit + daemon-reload
	if err := svc.RemoveService(); err != nil {
		fmt.Fprintf(os.Stderr, "卸载服务失败: %v\n", err)
		fmt.Fprintln(os.Stderr, "提示: 可先停止服务再重试：gopanel -service stop")
		logger.ServiceError("卸载系统服务失败：停止并删除 unit",
			zap.String("service", serviceName),
			zap.Error(err),
		)
		return 1
	}
	logger.ServiceInfo("服务已停止并删除 unit", zap.String("service", serviceName), zap.String("unit", serviceUnitPath))
	warnUninstallResidue(svc)
	removeCommandLink()
	_, _ = fmt.Fprintf(os.Stdout, "已卸载服务 %s.service（停止 + 禁用 + 删除 unit）\n", serviceName)
	printUninstallResidue()
	logger.ServiceInfo("系统服务卸载完成", zap.String("service", serviceName))
	return 0
}

// warnUninstallResidue 核查卸载是否真的干净。
//
// 不把「已卸载」建立在 RemoveService 的返回值上：unit 文件可能因权限或
// 路径差异留存，systemd 也可能仍报告服务存在——这两种情况都必须让用户看到，
// 否则会误以为已卸载、实则开机又自启。
func warnUninstallResidue(svc *glsm.Service) {
	if info, err := os.Stat(serviceUnitPath); err == nil {
		size := info.Size()
		fmt.Fprintf(os.Stderr, "警告: unit 文件仍然存在: %s（%d 字节），请手动检查权限后删除\n", serviceUnitPath, size)
		logger.ServiceWarn("unit 文件仍然存在",
			zap.String("unit", serviceUnitPath),
			zap.Int64("size", size),
		)
	}
	if svc.IsServiceExist() {
		fmt.Fprintf(os.Stderr, "警告: systemd 仍报告服务 %s.service 存在，请执行 systemctl status %s 查看\n", serviceName, serviceName)
		logger.ServiceWarn("systemd 仍报告服务存在", zap.String("service", serviceName))
	}
}

// removeCommandLink 删除全局命令软链 /usr/bin/gopanel。
// 仅当它确实指向本程序二进制时才删：被其他程序占用或指向别处时保留现状，
// 避免卸载顺手删掉用户自己的命令。
func removeCommandLink() {
	info, err := os.Lstat(commandLink)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return // 不存在或不是软链：无可清理
	}
	exe, err := realBinaryPath()
	if err != nil {
		return
	}
	target, err := os.Readlink(commandLink)
	if err != nil {
		return
	}
	if abs, err := filepath.Abs(target); err != nil || strings.Compare(abs, exe) != 0 {
		// 指向别处（其他安装位置 / 用户自建）：不碰
		return
	}
	if err := os.Remove(commandLink); err != nil {
		fmt.Fprintf(os.Stderr, "警告: 删除命令软链 %s 失败: %v（可手动删除）\n", commandLink, err)
		logger.ServiceWarn("删除命令软链失败", zap.String("link", commandLink), zap.Error(err))
		return
	}
	_, _ = fmt.Fprintf(os.Stdout, "已删除命令软链：%s\n", commandLink)
	logger.ServiceInfo("已删除命令软链", zap.String("link", commandLink), zap.String("target", target))
}

// printUninstallResidue 打印卸载后仍保留的内容与彻底清除方式。
// 卸载只摘掉服务，数据与程序刻意保留（误删无法恢复），
// 但必须说清「还剩什么、想彻底删怎么做」，否则用户无从判断是否卸载干净。
func printUninstallResidue() {
	dir := executableDirProbe()
	if strings.Compare(dir, "") == 0 {
		dir = "（安装目录未知）"
	}
	_, _ = fmt.Fprintln(os.Stdout, "以下内容按设计保留（如需彻底删除请手动清理）：")
	_, _ = fmt.Fprintf(os.Stdout, "  程序与数据目录: %s\n", dir)
	_, _ = fmt.Fprintf(os.Stdout, "  配置文件:       %s\n", config.EtcConfigFile)
	_, _ = fmt.Fprintf(os.Stdout, "  日志目录:       %s（服务操作日志见 service.log）\n", logger.Dir())
	_, _ = fmt.Fprintln(os.Stdout, "提示: 彻底清除可执行 rm -rf <安装目录> /etc/gopanel，或 bash scripts/install.sh -uninstall --purge")
}
