// service.go 系统服务安装 / 卸载 / 生命周期管理（-install / -uninstall / -service）。
//
// 基于 gitee.com/liumou_site/glsm/v2 实现 systemd 服务注册：
//   - 服务名 gopanel，unit 文件 /etc/systemd/system/gopanel.service；
//   - ExecStart 固定使用全局命令软链 /usr/bin/gopanel（见 serviceExecPath），
//     二进制无论落在安装目录（install.sh）还是 Go bin（go install），unit 都不变，
//     升级只替换软链目标或重装二进制，重启服务即运行新版本；
//   - WorkingDirectory 指向二进制真实所在目录（配置 / sqlite 数据均相对该目录）；
//   - 安装 = 写 unit + daemon-reload + enable（开机自启）+ start（幂等：
//     服务已存在时先清理重建，升级 / 重装场景复用同一条命令）；
//   - 卸载 = stop + disable + 删除 unit + daemon-reload。
//
// 仅 Linux + systemd + root 环境可用；其他环境明确报错退出，
// 不会静默降级为前台运行（前台运行请直接执行二进制，不带这些参数）。
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"gitee.com/liumou_site/glsm/v2"
)

// serviceName systemd 服务名（unit 文件名 = 服务名 + .service）。
const serviceName = "gopanel"

// commandLink 全局命令软链路径（与 install.sh 的 LINK_NAME 默认值一致）。
// systemd unit 的 ExecStart 固定使用该路径，兼容脚本安装与 go install 两种落位。
const commandLink = "/usr/bin/gopanel"

// serviceUsageText -install / -uninstall / -service 的帮助说明（插入 usage.go 的选项区）。
const serviceUsageText = `  -install           注册 systemd 服务（gopanel.service）并启动：写 unit +
                     daemon-reload + enable（开机自启）+ start（基于 glsm v2）；
                     需要 Linux root + systemd，其他环境明确报错
  -uninstall         卸载 systemd 服务：停止 + 禁用 + 删除 unit（不删除程序与数据）
  -service <action>  服务操作：status / start / stop / restart
`

// checkServiceEnv 校验服务管理环境：仅 Linux + root 可用（systemd 探测交给 glsm）。
func checkServiceEnv() error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("服务管理仅支持 Linux（当前 %s）；Windows / macOS 请直接前台运行", runtime.GOOS)
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("注册系统服务需要 root 权限，请使用 sudo 执行（sudo %s -install）", os.Args[0])
	}
	return nil
}

// realBinaryPath 当前进程二进制的真实绝对路径（解析符号链接）。
func realBinaryPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("无法获取程序路径: %w", err)
	}
	// 符号链接（如 /usr/bin/gopanel -> /opt/gopanel/GoPanel）解析为真实路径
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Abs(exe)
}

// ensureCommandLink 确保全局命令软链 /usr/bin/gopanel 指向当前二进制：
// 已是指向本程序的软链则不动；不存在则创建；指向别处或被普通文件占用时保留现状
// （ExecStart 回退真实路径，不破坏用户已有命令）。
func ensureCommandLink(realExe string) {
	if info, err := os.Lstat(commandLink); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			fmt.Fprintf(os.Stderr, "警告: %s 已存在且不是软链，保持不动（ExecStart 将使用真实路径）\n", commandLink)
			return
		}
		if target, err := os.Readlink(commandLink); err == nil {
			if abs, err := filepath.Abs(target); err == nil && abs == realExe {
				return // 已指向当前二进制
			}
		}
		// 软链存在但指向别处（旧安装位置）：更新为当前二进制
		_ = os.Remove(commandLink)
	}
	if err := os.Symlink(realExe, commandLink); err != nil {
		fmt.Fprintf(os.Stderr, "警告: 创建命令软链失败: %v（ExecStart 将使用真实路径）\n", err)
		return
	}
	fmt.Fprintf(os.Stdout, "已创建命令软链：%s -> %s\n", commandLink, realExe)
}

// serviceExecPath systemd ExecStart 使用的程序路径：
// 软链 /usr/bin/gopanel 存在且指向本程序时固定使用软链（升级 / 重装后 unit 无需
// 改动，go install 与脚本安装两种落位一致）；否则回退二进制真实路径。
func serviceExecPath(realExe string) string {
	if info, err := os.Lstat(commandLink); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(commandLink); err == nil {
			if abs, err := filepath.Abs(target); err == nil && abs == realExe {
				return commandLink
			}
		}
	}
	return realExe
}

// newService 构造 glsm 服务实例：ExecStart=命令软链（见 serviceExecPath），
// WorkingDir=二进制真实所在目录。
// root 下密码传空串（glsm 直接用 systemctl，不经过 sudo 认证）。
func newService() (*glsm.Service, error) {
	exe, err := realBinaryPath()
	if err != nil {
		return nil, err
	}
	svc, err := glsm.NewService(serviceName, "GoPanel Management Panel", serviceExecPath(exe), "")
	if err != nil {
		return nil, err
	}
	svc.WorkingDir = filepath.Dir(exe)
	svc.After = []string{"network-online.target"}
	svc.LimitNOFILE = 65535
	return svc, nil
}

// runServiceCommand 执行服务管理命令，返回进程退出码。
// 不读取配置、不连接数据库，在任何环境都能给出明确结果。
func runServiceCommand(opts cliOptions) int {
	switch {
	case opts.install:
		return serviceInstall()
	case opts.uninstall:
		return serviceUninstall()
	case opts.serviceAct != "":
		return serviceAction(opts.serviceAct)
	}
	return 0
}

// serviceInstall 注册并启动系统服务（-install）。
// 幂等：服务已存在（升级 / 重装场景）时先清理旧服务再重建——
// 停止旧进程、重写 unit，启动后即运行新版本。
func serviceInstall() int {
	if err := checkServiceEnv(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	realExe, err := realBinaryPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	ensureCommandLink(realExe)
	svc, err := newService()
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化服务失败: %v\n", err)
		return 1
	}
	if svc.IsServiceExist() {
		fmt.Fprintf(os.Stdout, "检测到已有服务 %s.service，更新并重启…\n", serviceName)
		if err := svc.RemoveService(); err != nil {
			fmt.Fprintf(os.Stderr, "更新服务失败（清理旧服务）: %v\n", err)
			return 1
		}
	}
	if err := svc.CreateService(); err != nil {
		fmt.Fprintf(os.Stderr, "注册服务失败: %v\n", err)
		return 1
	}
	fmt.Fprintf(os.Stdout, "已注册服务 %s.service（ExecStart=%s，工作目录 %s）\n", serviceName, serviceExecPath(realExe), svc.WorkingDir)
	if err := svc.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "启动服务失败（服务已注册，可稍后手动启动）: %v\n", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, "服务已启动并设为开机自启")
	fmt.Fprintln(os.Stdout, "访问面板：http://<本机IP>:12395（首次访问按向导初始化管理员）")
	fmt.Fprintln(os.Stdout, "常用操作：gopanel -service status|restart | gopanel -uninstall")
	return 0
}

// serviceUninstall 卸载系统服务（-uninstall）。
func serviceUninstall() int {
	if err := checkServiceEnv(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	svc, err := newService()
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化服务失败: %v\n", err)
		return 1
	}
	if err := svc.RemoveService(); err != nil {
		fmt.Fprintf(os.Stderr, "卸载服务失败: %v\n", err)
		return 1
	}
	fmt.Fprintf(os.Stdout, "已卸载服务 %s.service（程序与数据目录未删除；命令软链 %s 保留）\n", serviceName, commandLink)
	return 0
}

// serviceAction 服务生命周期操作（-service status|start|stop|restart）。
func serviceAction(action string) int {
	switch action {
	case "status", "start", "stop", "restart":
	default:
		fmt.Fprintf(os.Stderr, "未知服务操作: %s（可选 status/start/stop/restart）\n", action)
		return 1
	}
	if err := checkServiceEnv(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	svc, err := newService()
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化服务失败: %v\n", err)
		return 1
	}
	if !svc.IsServiceExist() {
		fmt.Fprintf(os.Stderr, "服务未安装：%s.service（请先执行 gopanel -install）\n", serviceName)
		return 1
	}
	switch action {
	case "status":
		text, err := svc.Status()
		if err != nil {
			fmt.Fprintf(os.Stderr, "获取服务状态失败: %v\n", err)
			return 1
		}
		fmt.Fprint(os.Stdout, text)
	case "start":
		if err := svc.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "启动服务失败: %v\n", err)
			return 1
		}
		fmt.Fprintln(os.Stdout, "服务已启动")
	case "stop":
		if err := svc.Stop(); err != nil {
			fmt.Fprintf(os.Stderr, "停止服务失败: %v\n", err)
			return 1
		}
		fmt.Fprintln(os.Stdout, "服务已停止")
	case "restart":
		if err := svc.RestartService(); err != nil {
			fmt.Fprintf(os.Stderr, "重启服务失败: %v\n", err)
			return 1
		}
		fmt.Fprintln(os.Stdout, "服务已重启")
	}
	return 0
}
