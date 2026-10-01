// service.go 系统服务安装 / 卸载 / 生命周期管理（-install / -uninstall / -service）。
//
// 基于 gitee.com/liumou_site/glsm/v2 实现 systemd 服务注册：
//   - 服务名 gopanel，unit 文件 /etc/systemd/system/gopanel.service；
//   - ExecStart 指向当前二进制（符号链接会解析为真实路径），
//     WorkingDirectory=二进制所在目录（配置 / sqlite 数据均相对该目录）；
//   - 安装 = 写 unit + daemon-reload + enable（开机自启）+ start；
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

// newService 构造 glsm 服务实例：ExecPath=当前二进制真实路径，WorkingDir=二进制目录。
// root 下密码传空串（glsm 直接用 systemctl，不经过 sudo 认证）。
func newService() (*glsm.Service, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("无法获取程序路径: %w", err)
	}
	// 符号链接（如 /usr/local/bin/gopanel -> /opt/gopanel/GoPanel）解析为真实路径，
	// 保证 ExecStart / WorkingDirectory 指向实际安装目录
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if exe, err = filepath.Abs(exe); err != nil {
		return nil, fmt.Errorf("无法解析程序绝对路径: %w", err)
	}

	svc, err := glsm.NewService(serviceName, "GoPanel Management Panel", exe, "")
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
func serviceInstall() int {
	if err := checkServiceEnv(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	svc, err := newService()
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化服务失败: %v\n", err)
		return 1
	}
	if err := svc.CreateService(); err != nil {
		fmt.Fprintf(os.Stderr, "注册服务失败: %v\n", err)
		return 1
	}
	fmt.Printf("已注册服务 %s.service（%s）\n", serviceName, svc.ExecPath)
	if err := svc.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "启动服务失败（服务已注册，可稍后手动启动）: %v\n", err)
		return 1
	}
	fmt.Println("服务已启动并设为开机自启")
	fmt.Println("访问面板：http://<本机IP>:12395（首次访问按向导初始化管理员）")
	fmt.Println("常用操作：GoPanel -service status|restart | GoPanel -uninstall")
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
	fmt.Printf("已卸载服务 %s.service（程序与数据目录未删除）\n", serviceName)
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
		fmt.Fprintf(os.Stderr, "服务未安装：%s.service（请先执行 GoPanel -install）\n", serviceName)
		return 1
	}
	switch action {
	case "status":
		text, err := svc.Status()
		if err != nil {
			fmt.Fprintf(os.Stderr, "获取服务状态失败: %v\n", err)
			return 1
		}
		fmt.Print(text)
	case "start":
		if err := svc.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "启动服务失败: %v\n", err)
			return 1
		}
		fmt.Println("服务已启动")
	case "stop":
		if err := svc.Stop(); err != nil {
			fmt.Fprintf(os.Stderr, "停止服务失败: %v\n", err)
			return 1
		}
		fmt.Println("服务已停止")
	case "restart":
		if err := svc.RestartService(); err != nil {
			fmt.Fprintf(os.Stderr, "重启服务失败: %v\n", err)
			return 1
		}
		fmt.Println("服务已重启")
	}
	return 0
}
