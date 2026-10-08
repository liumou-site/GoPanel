// service.go 系统服务安装 / 生命周期管理（-install / -service）。
//
// 基于 gitee.com/liumou_site/glsm/v2 实现 systemd 服务注册：
//   - 服务名 gopanel，unit 文件 /etc/systemd/system/gopanel.service；
//   - ExecStart 固定使用全局命令软链 /usr/bin/gopanel（见 serviceExecPath），
//     二进制无论落在安装目录（install.sh）还是 Go bin（go install），unit 都不变，
//     升级只替换软链目标或重装二进制，重启服务即运行新版本；
//   - WorkingDirectory 指向二进制真实所在目录（配置 / sqlite 数据均相对该目录）；
//   - 安装 = 写 unit + daemon-reload + enable（开机自启）+ start（幂等：
//     服务已存在时先清理重建，升级 / 重装场景复用同一条命令）。
//
// 卸载流程见 uninstall.go（独立成文件：本文件已接近 funlen 上限）。
//
// 安装成功后打印的「访问面板」地址见 printAccessURLs：遍历本机各网卡 IPv4
// 逐个拼完整 URL（internal/netaddr），不再给 http://<本机IP>:12395 这种占位符。
//
// 仅 Linux + systemd + root 环境可用；其他环境明确报错退出，
// 不会静默降级为前台运行（前台运行请直接执行二进制，不带这些参数）。
//
// 「不碰启动链路」是本文件的硬约束：服务管理一律排在配置加载与数据库
// 初始化之前（见 main.go 的分支顺序），因此配置损坏、数据库不可达、
// 端口已被占用时依然能完成卸载 / 启停——这类场景恰恰最需要这些命令。
// 代价是主 logger 尚未初始化，结构化日志会全部缺失，
// 故每一步都额外写 service.log（见 internal/log/service.go）。
package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gitee.com/liumou_site/glsm/v2"
	"go.uber.org/zap"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	"cnb.cool/liumou.site/GoPanel/internal/netaddr"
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
                     上述选项均可省略横线写成子命令：install / uninstall /
                     service <action> / status / start / stop / restart
`

// serviceUnitPath systemd unit 文件路径（仅用于展示与残留核查，不参与写入）。
// glsm 内部按同一约定生成，此处只做「卸载后是否真的删掉了」的比对。
const serviceUnitPath = "/etc/systemd/system/" + serviceName + ".service"

// checkServiceEnv 校验服务管理环境：仅 Linux + root 可用（systemd 探测交给 glsm）。
// action 用于错误提示：非 root 时提示里必须复述用户实际执行的子命令，
// 否则照着提示执行 `-install` 会把误操作变成一次安装。
func checkServiceEnv(action string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("服务管理仅支持 Linux（当前 %s）；Windows / macOS 请直接前台运行", runtime.GOOS)
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("服务管理需要 root 权限，请使用 sudo 执行（sudo %s %s）", os.Args[0], action)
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
	_, _ = fmt.Fprintf(os.Stdout, "已创建命令软链：%s -> %s\n", commandLink, realExe)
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
// WorkingDir=二进制真实所在目录，PIDFile=标准运行时 PID 文件
// （/run/gopanel.pid，进程启动时自写、优雅退出时清除，见 pidfile.go；
// Type=simple 下 systemd 不依赖它追踪主进程，声明是为给监控 / 运维脚本
// 提供标准定位入口，路径与进程实际写入保持一致）。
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
	svc.PIDFile = pidFilePrimary
	return svc, nil
}

// printAccessURLs 打印面板访问地址：遍历本机所有非回环网卡的 IPv4，
// 逐个拼成可直接粘贴的完整 URL（多网卡机器不必再猜该用哪个 IP），
// 回环地址单列一条（SSH 端口转发 / 本机反代场景用）。
//
// 站点地址（域名 / 反代部署）优先取 GOPANEL_BASE_URL / config.server.site_url：
// 那种场景下网卡 IP 拼出来的地址一律不通，多列只会误导。
//
// 本函数在服务安装成功后调用，配置读取失败不算错误——按默认端口拼即可，
// 网卡地址与端口无关，装完了就是能访问。
func printAccessURLs(out io.Writer) {
	_, _ = fmt.Fprintln(out, "访问面板（首次访问按向导初始化管理员）：")
	for _, u := range netaddr.URLs(accessSiteURL(), accessPort()) {
		_, _ = fmt.Fprintln(out, "  "+u)
	}
}

// accessPort 面板监听端口：配置读不到时用内置默认端口（12395）。
func accessPort() int {
	cfg, err := config.Load(resolveConfigFile(""))
	if err != nil || cfg == nil || cfg.Server.Port <= 0 {
		return config.DefaultPort
	}
	return cfg.Server.Port
}

// accessSiteURL 显式配置的站点地址（域名 / 反代部署）：环境变量优先，其次配置文件。
// 环境变量先取是为了不依赖配置文件是否可读——排障时经常只剩一个变量。
func accessSiteURL() string {
	if v := strings.TrimSpace(os.Getenv(envBaseURL)); v != "" {
		return v
	}
	cfg, err := config.Load(resolveConfigFile(""))
	if err != nil || cfg == nil {
		return ""
	}
	return cfg.Server.SiteURL
}

// runServiceCommand 执行服务管理命令，返回进程退出码。
// 不读取配置、不连接数据库，在任何环境都能给出明确结果。
//
// 整条路径不初始化主日志（必须在配置 / 数据库异常时仍可用），
// 但会把每一步写进 service.log 并在退出前落盘。
func runServiceCommand(opts cliOptions) int {
	defer logger.SyncService()
	switch {
	case opts.serviceInvalid:
		fmt.Fprintln(os.Stderr, "服务操作缺少动作名（可选 status / start / stop / restart）")
		logger.ServiceError("服务操作参数非法", zap.String("reason", "缺少动作名"))
		return 1
	case opts.install:
		return serviceInstall()
	case opts.uninstall:
		return serviceUninstall()
	case opts.serviceAct != "":
		return serviceAction(opts.serviceAct)
	}
	return 0
}

// serviceInstall 注册并启动系统服务（-install / install）。
// 幂等：服务已存在（升级 / 重装场景）时先清理旧服务再重建——
// 停止旧进程、重写 unit，启动后即运行新版本。
func serviceInstall() int {
	logger.ServiceInfo("开始安装系统服务",
		zap.String("service", serviceName),
		zap.String("unit", serviceUnitPath),
	)
	if err := checkServiceEnv("-install"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		logger.ServiceError("安装系统服务失败：环境校验不通过", zap.Error(err))
		return 1
	}
	realExe, err := realBinaryPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		logger.ServiceError("安装系统服务失败：无法定位二进制", zap.Error(err))
		return 1
	}
	logger.ServiceInfo("安装环境校验通过", zap.String("binary", realExe))
	ensureCommandLink(realExe)
	svc, err := newService()
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化服务失败: %v\n", err)
		logger.ServiceError("安装系统服务失败：初始化服务实例", zap.Error(err))
		return 1
	}
	if svc.IsServiceExist() {
		_, _ = fmt.Fprintf(os.Stdout, "检测到已有服务 %s.service，更新并重启…\n", serviceName)
		logger.ServiceInfo("检测到已存在的服务，先清理再重建", zap.String("service", serviceName))
		if err := svc.RemoveService(); err != nil {
			fmt.Fprintf(os.Stderr, "更新服务失败（清理旧服务）: %v\n", err)
			logger.ServiceError("安装系统服务失败：清理旧服务", zap.Error(err))
			return 1
		}
	}
	if err := svc.CreateService(); err != nil {
		fmt.Fprintf(os.Stderr, "注册服务失败: %v\n", err)
		logger.ServiceError("安装系统服务失败：写 unit", zap.Error(err))
		return 1
	}
	execPath := serviceExecPath(realExe)
	_, _ = fmt.Fprintf(os.Stdout, "已注册服务 %s.service（ExecStart=%s，工作目录 %s）\n", serviceName, execPath, svc.WorkingDir)
	logger.ServiceInfo("服务 unit 已写入",
		zap.String("service", serviceName),
		zap.String("unit", serviceUnitPath),
		zap.String("exec_start", execPath),
		zap.String("working_dir", svc.WorkingDir),
	)
	if err := svc.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "启动服务失败（服务已注册，可稍后手动启动）: %v\n", err)
		logger.ServiceError("服务已注册但启动失败", zap.Error(err))
		return 1
	}
	_, _ = fmt.Fprintln(os.Stdout, "服务已启动并设为开机自启")
	printAccessURLs(os.Stdout)
	_, _ = fmt.Fprintln(os.Stdout, "常用操作：gopanel -service status|restart | gopanel -uninstall")
	logger.ServiceInfo("系统服务安装完成", zap.String("service", serviceName), zap.String("exec_start", execPath))
	return 0
}

// serviceAction 服务生命周期操作（-service status|start|stop|restart，
// 亦可写成裸词 status / start / stop / restart）。
func serviceAction(action string) int {
	switch action {
	case "status", "start", "stop", "restart":
	default:
		fmt.Fprintf(os.Stderr, "未知服务操作: %s（可选 status/start/stop/restart）\n", action)
		logger.ServiceError("服务操作非法", zap.String("action", action))
		return 1
	}
	logger.ServiceInfo("开始服务操作", zap.String("service", serviceName), zap.String("action", action))
	if err := checkServiceEnv("-service " + action); err != nil {
		fmt.Fprintln(os.Stderr, err)
		logger.ServiceError("服务操作失败：环境校验不通过", zap.String("action", action), zap.Error(err))
		return 1
	}
	svc, err := newService()
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化服务失败: %v\n", err)
		logger.ServiceError("服务操作失败：初始化服务实例", zap.String("action", action), zap.Error(err))
		return 1
	}
	if !svc.IsServiceExist() {
		fmt.Fprintf(os.Stderr, "服务未安装：%s.service（请先执行 gopanel -install）\n", serviceName)
		logger.ServiceError("服务操作失败：服务未安装", zap.String("action", action))
		return 1
	}
	switch action {
	case "status":
		text, err := svc.Status()
		if err != nil {
			fmt.Fprintf(os.Stderr, "获取服务状态失败: %v\n", err)
			logger.ServiceError("获取服务状态失败", zap.Error(err))
			return 1
		}
		_, _ = fmt.Fprint(os.Stdout, text)
		logger.ServiceInfo("已获取服务状态", zap.String("service", serviceName))
	case "start":
		if err := svc.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "启动服务失败: %v\n", err)
			logger.ServiceError("启动服务失败", zap.Error(err))
			return 1
		}
		_, _ = fmt.Fprintln(os.Stdout, "服务已启动")
		logger.ServiceInfo("服务已启动", zap.String("service", serviceName))
	case "stop":
		if err := svc.Stop(); err != nil {
			fmt.Fprintf(os.Stderr, "停止服务失败: %v\n", err)
			logger.ServiceError("停止服务失败", zap.Error(err))
			return 1
		}
		_, _ = fmt.Fprintln(os.Stdout, "服务已停止")
		logger.ServiceInfo("服务已停止", zap.String("service", serviceName))
	case "restart":
		if err := svc.RestartService(); err != nil {
			fmt.Fprintf(os.Stderr, "重启服务失败: %v\n", err)
			logger.ServiceError("重启服务失败", zap.Error(err))
			return 1
		}
		_, _ = fmt.Fprintln(os.Stdout, "服务已重启")
		logger.ServiceInfo("服务已重启", zap.String("service", serviceName))
	}
	return 0
}
