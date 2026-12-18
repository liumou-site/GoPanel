// routes_config.go 「配置类」与「宿主机工具」两个业务域的装配。
//
// 从 routes.go 拆出的原因：routes.go 只保留装配主线（引擎 / 中间件链 / 各域挂载
// 顺序与启动副作用），按域展开的注册清单放这里，避免主线的行数随迁移域增加失控。
//
// 两个函数的分界是数据面：
//   - registerSettingsAndContainerRoutes 读写面板自身配置与外部系统对接参数
//     （数据共享、配置同步、白名单、DNS 联动、容器管理、定时任务、AI 资产）
//   - registerHostToolRoutes             动的是宿主机本体（文件、服务、设置、数据库）
package server

import (
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	aiassethandler "cnb.cool/liumou178/GoPanel/internal/handler/aiasset"
	aiassistanthandler "cnb.cool/liumou178/GoPanel/internal/handler/aiassistant"
	assetpackhandler "cnb.cool/liumou178/GoPanel/internal/handler/assetpack"
	automationhandler "cnb.cool/liumou178/GoPanel/internal/handler/automation"
	backuphandler "cnb.cool/liumou178/GoPanel/internal/handler/backup"
	configsynchandler "cnb.cool/liumou178/GoPanel/internal/handler/configsync"
	containerhandler "cnb.cool/liumou178/GoPanel/internal/handler/container"
	cronhandler "cnb.cool/liumou178/GoPanel/internal/handler/cron"
	databasehandler "cnb.cool/liumou178/GoPanel/internal/handler/database"
	datasharehandler "cnb.cool/liumou178/GoPanel/internal/handler/datashare"
	dnslinkhandler "cnb.cool/liumou178/GoPanel/internal/handler/dnslink"
	filehandler "cnb.cool/liumou178/GoPanel/internal/handler/file"
	hostallowlisthandler "cnb.cool/liumou178/GoPanel/internal/handler/hostallowlist"
	ipwhitelisthandler "cnb.cool/liumou178/GoPanel/internal/handler/ipwhitelist"
	mcphandler "cnb.cool/liumou178/GoPanel/internal/handler/mcp"
	serviceshandler "cnb.cool/liumou178/GoPanel/internal/handler/services"
	settingshandler "cnb.cool/liumou178/GoPanel/internal/handler/settings"
	systemdhandler "cnb.cool/liumou178/GoPanel/internal/handler/systemd"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	aiassetsvc "cnb.cool/liumou178/GoPanel/internal/service/aiasset"
	aiassistantsvc "cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
	assetpacksvc "cnb.cool/liumou178/GoPanel/internal/service/assetpack"
	backupsvc "cnb.cool/liumou178/GoPanel/internal/service/backup"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	dbsvc "cnb.cool/liumou178/GoPanel/internal/service/database"
	dnsaccountsvc "cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	filesvc "cnb.cool/liumou178/GoPanel/internal/service/file"
	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
	configsyncsvc "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"
)

// registerSettingsAndContainerRoutes 装配系统设置之外的「配置类」业务域：
// 数据共享、配置同步、IP 白名单、访问 URL 白名单、DNS 联动、容器管理（含 WS 终端）、
// 定时任务。它们与 registerHostToolRoutes 的区别只是数据面：这里读写的是面板自身
// 的配置与外部系统对接参数，工具域动的是宿主机。
func registerSettingsAndContainerRoutes(authed, api *gin.RouterGroup) {
	// 数据共享设置（版本 / 架构 / 应用清单上报；默认开启，可在此关闭）
	datasharehandler.New().Register(authed.Group(`/manager/settings`))
	configsynchandler.New(configsyncsvc.ConfigSyncSvc).Register(authed.Group(`/config-sync`))
	ipwhitelisthandler.New().Register(authed.Group(`/ip-whitelist`))
	// 访问 URL 白名单（新前端 manager/host_allowlist 页面依赖）
	hostallowlisthandler.New().Register(authed.Group(`/manager/host-allowlist`))
	// DNS 解析记录联动（经 API Key 调用外部 dns-go 服务，manager/dns 页面依赖）
	dnslinkhandler.New(dnsaccountsvc.NewService()).Register(authed.Group(`/manager/dns`))
	// 自动化部署：runner-go 接入与接收镜像更新任务、应用自动更新设置
	automationhandler.New().Register(authed.Group(`/manager/settings`))
	// 容器管理（新前端 manager/docker 页面依赖：容器/镜像/网络/卷 + 配置导出）
	containerhandler.New(containersvc.Svc).Register(authed.Group(`/manager/container`))
	// 容器 WebSocket 终端（浏览器 WS 无法携带 Authorization 头，由一次性票据鉴权；
	// 仍置于 EntranceGuard 之后维持安全入口约束）
	containerhandler.New(containersvc.Svc).RegisterPublic(api.Group(`/manager/container`))
	// 定时任务（宿主机 crontab 管理：用户 crontab / /etc/crontab / /etc/cron.d）
	cronhandler.New().Register(authed.Group(`/cron`))
}

// registerAIPlatformRoutes 装配 AI 平台域：资产巡检、助手路由、MCP 端点，
// 以及数据工具（api_request / MCP）的进程内自调用通道注入。
// 引擎闭包在请求期才执行，此处注册顺序不影响其可见的路由集合。
func registerAIPlatformRoutes(authed *gin.RouterGroup, engine *gin.Engine) {
	// AI 平台资产：内置平台初始化、后台状态/余额巡检与管理接口
	if err := aiassetsvc.Svc.EnsureBuiltins(); err != nil {
		logger.Warn(`初始化内置 AI 平台失败`, zap.Error(err))
	}
	aiassetsvc.Svc.StartStatusLoop()
	aiassethandler.New(aiassetsvc.Svc).Register(authed.Group(`/aiasset`))
	aiassistanthandler.New().Register(authed.Group(`/ai`))
	// MCP 端点：外部 AI 工具经 API Key / 登录会话鉴权查询面板数据。
	// 挂 authed 链后同时受安全入口、AuthRequired 与 Authz 约束；API Key 走
	// X-API-Key 或 Authorization: Bearer，和普通接口同一套认证/授权口径。
	mcphandler.New().Register(authed.Group(`/mcp`))
	// 数据工具经真实路由链执行（含 RBAC 与入口守卫语义）
	aiassistantsvc.SetInvoker(aiassistantsvc.NewInvoker(engine))
}

// bootFirewallBackground 防火墙域的启动副作用：端口转发启动恢复（systemd 自愈 +
// 面板托管重拉，异步、失败只记单条 last_error）与源端口状态定时检测
// （测试环境不启动：后台循环会与临时库的生命周期交叉，列表按需补测已足够）。
func bootFirewallBackground(cfg *config.Config) {
	go firewallsvc.ForwardSvc.Recover()
	if !strings.EqualFold(cfg.Sys.Env, `test`) {
		firewallsvc.ForwardSvc.StartPortMonitor()
	}
}

// registerHostToolRoutes 装配宿主机工具域：文件管理、系统服务（catalog 清单 +
// systemd 原生 unit）、系统设置、数据库管理与导入导出。
//
// api 为仅过 EntranceGuard 的免登录链：浏览器 WebSocket 带不了 Authorization 头，
// 终端类端点（容器 / 数据库）只能挂在这条链上并改由一次性票据鉴权。
func registerHostToolRoutes(authed, api *gin.RouterGroup) {
	// 文件管理（新前端 manager/file 页面依赖：浏览/读写/上传下载/压缩解压/权限）
	filehandler.New(filesvc.Svc).Register(authed.Group(`/manager/file`))
	// 系统服务管理（新前端 manager/services 页面依赖：nginx/caddy 等服务状态与生命周期）
	serviceshandler.New().Register(authed.Group(`/manager/services`))
	// systemd 原生单元管理（主机管理 → systemd 服务：任意 .service 列表、详情、日志、启停）
	systemdhandler.New().Register(authed.Group(`/manager/systemd`))
	// 系统设置（新前端 manager/settings 页面依赖：当前提供自定义 DNS 设置组）
	settingshandler.New().Register(authed.Group(`/manager/settings`))
	settingshandler.New().RegisterAPIKey(authed.Group(`/manager/apikey`))
	// 数据库管理（新前端 manager/database 页面依赖：实例/库/账号/授权/备份恢复）
	databasehandler.New(dbsvc.Svc).Register(authed.Group(`/manager/database`))
	// 数据库实例 WebSocket 终端（一次性票据鉴权；仍受安全入口约束）
	databasehandler.New(dbsvc.Svc).RegisterTerminalWS(api.Group(`/manager/database`))
	// 导入导出（仅资产 JSON / 全量 ZIP，引用校验 + 幂等 upsert / 整库恢复）
	assetpackhandler.New(assetpacksvc.New()).Register(authed.Group(`/assetpack`))
	// 备份中心（应用 / 数据库 / 目录备份与恢复；启动副作用见 bootBackupCenter）
	backuphandler.New(backupsvc.Svc).Register(authed.Group(`/backup`))
}
