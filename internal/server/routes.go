// routes.go 业务路由装配：把各业务域的 handler 挂到 gin 引擎上。
//
// 与 server.go 分离的原因与 frontend_assets.go 同源——单文件有行数上限
// （.golangci.yml funlen / tool/checkline），而路由装配会随迁移域增加持续变形，
// 混在 New 里既撑行数又淹没「引擎与中间件生命周期」这条主线的可读性。
//
// 分工：
//   - server.go  创建引擎、配置信任代理、装配全局中间件链、构造 Server 并收尾
//   - routes.go  只负责「哪些域、挂在哪条鉴权链下、注册哪些免登录入口」
//
// 三条挂载链的区别（安全语义都在中间件上，注册顺序不改变语义）：
//   - api      经 EntranceGuard：安全入口启用时未携带入口凭据一律 401
//   - authed   经 AuthRequired：会话 / Bearer 双通道登录态
//   - 免登录分支（各 handler 的 RegisterPublic）：浏览器 WebSocket 无法携带
//     Authorization 头，改由一次性票据鉴权，但仍挂在 api 组下维持入口约束
package server

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"cnb.cool/liumou178/GoPanel/internal/config"
	assetpackhandler "cnb.cool/liumou178/GoPanel/internal/handler/assetpack"
	authhandler "cnb.cool/liumou178/GoPanel/internal/handler/auth"
	backuphandler "cnb.cool/liumou178/GoPanel/internal/handler/backup"
	bastionhandler "cnb.cool/liumou178/GoPanel/internal/handler/bastion"
	certificatehandler "cnb.cool/liumou178/GoPanel/internal/handler/certificate"
	configpathhandler "cnb.cool/liumou178/GoPanel/internal/handler/configpath"
	configsynchandler "cnb.cool/liumou178/GoPanel/internal/handler/configsync"
	corshandler "cnb.cool/liumou178/GoPanel/internal/handler/cors"
	cronhandler "cnb.cool/liumou178/GoPanel/internal/handler/cron"
	dashboardhandler "cnb.cool/liumou178/GoPanel/internal/handler/dashboard"
	databasehandler "cnb.cool/liumou178/GoPanel/internal/handler/database"
	datasharehandler "cnb.cool/liumou178/GoPanel/internal/handler/datashare"
	desktophandler "cnb.cool/liumou178/GoPanel/internal/handler/desktop"
	dnsaccounthandler "cnb.cool/liumou178/GoPanel/internal/handler/dnsaccount"
	dnslinkhandler "cnb.cool/liumou178/GoPanel/internal/handler/dnslink"
	dockerhandler "cnb.cool/liumou178/GoPanel/internal/handler/docker"
	filehandler "cnb.cool/liumou178/GoPanel/internal/handler/file"
	firewallhandler "cnb.cool/liumou178/GoPanel/internal/handler/firewall"
	frontend "cnb.cool/liumou178/GoPanel/internal/handler/frontend"
	hostallowlisthandler "cnb.cool/liumou178/GoPanel/internal/handler/hostallowlist"
	hostnodehandler "cnb.cool/liumou178/GoPanel/internal/handler/hostnode"
	ipwhitelisthandler "cnb.cool/liumou178/GoPanel/internal/handler/ipwhitelist"
	loginlockhandler "cnb.cool/liumou178/GoPanel/internal/handler/loginlock"
	notifyhandler "cnb.cool/liumou178/GoPanel/internal/handler/notify"
	operationloghandler "cnb.cool/liumou178/GoPanel/internal/handler/operationlog"
	porthandler "cnb.cool/liumou178/GoPanel/internal/handler/port"
	proxyhandler "cnb.cool/liumou178/GoPanel/internal/handler/proxy"
	routehandler "cnb.cool/liumou178/GoPanel/internal/handler/route"
	safeentryhandler "cnb.cool/liumou178/GoPanel/internal/handler/safeentry"
	serviceshandler "cnb.cool/liumou178/GoPanel/internal/handler/services"
	settingshandler "cnb.cool/liumou178/GoPanel/internal/handler/settings"
	"cnb.cool/liumou178/GoPanel/internal/handler/setup"
	sshhandler "cnb.cool/liumou178/GoPanel/internal/handler/ssh"
	storehandler "cnb.cool/liumou178/GoPanel/internal/handler/store"
	sysinfohandler "cnb.cool/liumou178/GoPanel/internal/handler/sysinfo"
	taskhandler "cnb.cool/liumou178/GoPanel/internal/handler/task"
	upgradehandler "cnb.cool/liumou178/GoPanel/internal/handler/upgrade"
	upstreamhandler "cnb.cool/liumou178/GoPanel/internal/handler/upstream"
	userhandler "cnb.cool/liumou178/GoPanel/internal/handler/user"
	wafhandler "cnb.cool/liumou178/GoPanel/internal/handler/waf"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	assetpacksvc "cnb.cool/liumou178/GoPanel/internal/service/assetpack"
	authsvc "cnb.cool/liumou178/GoPanel/internal/service/auth"
	bastionsvc "cnb.cool/liumou178/GoPanel/internal/service/bastion"
	dashboardsvc "cnb.cool/liumou178/GoPanel/internal/service/dashboard"
	dbsvc "cnb.cool/liumou178/GoPanel/internal/service/database"
	dnsaccountsvc "cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	dockersvc "cnb.cool/liumou178/GoPanel/internal/service/docker"
	filesvc "cnb.cool/liumou178/GoPanel/internal/service/file"
	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"
	operationlogsvc "cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	portsvc "cnb.cool/liumou178/GoPanel/internal/service/port"
	proxysvc "cnb.cool/liumou178/GoPanel/internal/service/proxy"
	routesvc "cnb.cool/liumou178/GoPanel/internal/service/route"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	setupsvc "cnb.cool/liumou178/GoPanel/internal/service/setup"
	sshguardsvc "cnb.cool/liumou178/GoPanel/internal/service/sshguard"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	sslacme "cnb.cool/liumou178/GoPanel/internal/service/ssl/acme"
	storeSvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	configsyncsvc "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"
	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	upgradesvc "cnb.cool/liumou178/GoPanel/internal/service/upgrade"
	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"
	usersvc "cnb.cool/liumou178/GoPanel/internal/service/user"
	wafsvc "cnb.cool/liumou178/GoPanel/internal/service/waf"
)

// registerRoutes 装配全部业务路由并返回前端兜底路由的注册函数。
//
// 只装业务域与免登录入口；/healthz 由 New 自己挂（引擎级探活，不属于业务域）。
// 返回的 noRoute 由调用方在最后执行（gin 只有一条 NoRoute，晚挂覆盖早挂，
// 集中到调用方便于看清「SPA 兜底必须最后」这一约束）。
func registerRoutes(e *gin.Engine, cfg *config.Config, s *Server) func() {
	// 按域装配（随迁移逐步增加）
	// 用户仓储单例：登录（service/auth）、安装（service/setup）与本域 service 共用，
	// 保证会话/安装/改密走同一份数据访问（ISSUE #213）
	users := user.New()
	usersSvc := usersvc.New(users)
	authH := authhandler.New(authhandler.NewParams{
		Login: authsvc.NewLogin(users), Session: s.Sessions, Tokens: s.Tokens,
		Captcha: auth.NewCaptcha(), Setup: setupsvc.New(users), Cfg: cfg,
	})
	// 安全入口中间件：启用时除白名单（/api/auth/entry、/api/auth/safe-entry-guide）外，
	// 所有 /api 请求必须携带 EntranceCode 头 / SecurityEntrance Cookie（base64），
	// 不一致直接 401 拦截（不暴露实际入口路径）
	api := e.Group(`/api`, middleware.EntranceGuard())
	authH.Register(api)

	// 安装向导（公开接口：/api/setup/state、/api/setup/admin）
	// 与前端 client.ts 的 baseURL(/api) 对齐；ISSUE #161 前注册在裸 /setup 下，
	// 导致前端 POST /api/setup/admin 全部 404。
	setupH := setup.New(setupsvc.New(users))
	setupH.Register(api)
	// 安装进度轮询（前端 Setup 向导在提交管理员后轮询 /api/progress）
	api.GET(`/progress`, setupH.Progress)

	// 登录态业务域（随迁移逐步增加）
	authed := e.Group(`/api`, middleware.AuthRequired(s.Sessions, s.Tokens))
	// 当前登录用户信息（新前端 getCurrentUser 依赖）
	userhandler.New(usersSvc).Register(authed.Group(`/user`))
	// 首页资源统计（新前端 manager/dashboard 首页依赖）
	dashboardhandler.New(dashboardsvc.New()).Register(authed.Group(`/dashboard`))
	// 安全入口管理（新前端 manager/safe_entry 页面依赖）
	safeentryhandler.New().Register(authed.Group(`/manager/safe_entry`))
	upstreamSvc := upsvc.New()
	// 上游健康检测后台巡检：面板启动即开始不间断检测启用状态的上游
	upstreamSvc.StartHealthLoop()
	upstreamH := upstreamhandler.New(upstreamSvc)
	upstreamH.Register(authed.Group(`/upstream`))
	proxyH := proxyhandler.New(proxysvc.New())
	proxyH.Register(authed.Group(`/proxy`))
	bootProxyStack(cfg)
	// 主机节点：主节点侧管理受管节点（CRUD / 在线探测 / 令牌签发）。
	// 实例在 hostnode 业务域、周期监控与资源反代网关之间共享，
	// 避免同一份节点数据被两份服务实例各持一套缓存/监控。
	hostNodes := hostnodesvc.New()
	hostnodehandler.New(hostNodes).Register(authed.Group(`/hostnode`))
	hostNodes.StartMonitor()
	// 通知中心多节点判定：存在受管节点时前端为消息显示节点标签
	// （hostnode 域与 notify 域不能互相 import，经注入解耦，同 SetChildNodeChecker 模式）
	notifysvc.Svc.SetMultiNodeChecker(hostNodes.HasManaged)
	registerCertAndDNSServices(authed)
	// 任务中心：应用安装等后台任务；启动时把遗留的运行中任务置为失败
	taskhandler.New(tasksvc.Svc).Register(authed.Group(`/tasks`))
	tasksvc.Svc.Recover()
	// 宿主机 WebSocket 终端与远程桌面（面板直接 fork PTY / 协议桥转发桌面，均不依赖 sshd；
	// 浏览器 WS 无法携带 Authorization 头，由一次性票据鉴权；仍置于 EntranceGuard
	// 之后维持安全入口约束）
	registerHostRemoteRoutes(authed, api)
	dnsH := dnsaccounthandler.New(dnsaccountsvc.NewService())
	dnsH.Register(authed.Group(`/dnsaccount`))
	storehandler.New(storeSvc.StoreSvc).Register(authed.Group(`/store`))
	firewallhandler.New(firewallsvc.FirewallSvc).Register(authed.Group(`/firewall`))
	porthandler.New(portsvc.PortSvc).Register(authed.Group(`/port`))
	// WAF 管理（Coraza 引擎：全局/站点级设置、自定义规则、审计日志）
	wafhandler.New(wafsvc.New()).Register(authed.Group(`/waf`))
	// 系统路由管理（内核路由表 / 策略路由读写：默认网关、静态路由、按源选路）
	routehandler.New(routesvc.Svc).Register(authed.Group(`/route`))
	// 宿主机运行信息（含实时指标 WebSocket 流：浏览器 WS 无法携带 Authorization 头，
	// 由一次性票据鉴权；WS 路由仍置于 EntranceGuard 之后维持安全入口约束）
	sysinfoH := sysinfohandler.New(sysinfosvc.SysInfoSvc)
	sysinfoH.Register(authed.Group(`/system`))
	sysinfoH.RegisterPublic(api.Group(`/system`))
	// 全量数据导出/导入（data/ + config/config.toml 打包 ZIP，跨机迁移/恢复）
	backuphandler.New().Register(authed.Group(`/backup`))
	upgradehandler.New(upgradesvc.UpgradeSvc).Register(authed.Group(`/upgrade`))
	// 站内消息通知（新版本发现 / 升级链路事件等），前端轮询列表与未读数
	notifyhandler.New().Register(authed.Group(`/notify`))
	bastionH := bastionhandler.New(bastionsvc.BastionSvc)
	bastionH.Register(authed.Group(`/bastion`))
	// 堡垒机启动初始化：主密钥就绪（缺失则生成随机密钥文件）+ 清理残留在线会话
	bastionsvc.BastionBootstrap()
	// WebSocket 终端免 Bearer 登录（浏览器 WS 无法携带 Authorization 头），
	// 由一次性短时效票据鉴权；仍置于 EntranceGuard 之后维持安全入口约束
	bastionH.RegisterPublic(api.Group(`/bastion`))
	corshandler.New().Register(authed.Group(`/cors`))
	loginlockhandler.New().Register(authed.Group(`/login-lock`))
	// 操作日志（面板写操作 / 登录事件 / 访问拦截的审计入口）
	operationloghandler.New(operationlogsvc.Svc()).Register(authed.Group(`/operation-log`))
	configpathhandler.New().Register(authed.Group(`/config-path`))
	registerSettingsAndContainerRoutes(authed, api)
	registerHostToolRoutes(authed, api)

	// 多主机节点：子节点 agent 协议 + 资源域白名单 + 主节点资源反代网关
	// （链接线与白名单见 routes_agent.go）
	registerAgentAndNodeGateway(e, authed, hostNodes, cfg)

	// 端口转发启动恢复：把存档中启用中的规则拉回运行态（systemd 自愈 +
	// 面板托管重拉）。异步执行，失败只记单条 last_error，不阻塞启动。
	go firewallsvc.ForwardSvc.Recover()
	// 源端口状态后台定时检测：转发列表的「源端口状态」列读它的缓存，
	// 周期性核对端口是否真的被本规则的 socat 监听（或被其他进程抢占）。
	// 测试环境不启动：后台循环会与临时库的生命周期交叉，列表按需补测已足够。
	if cfg.Sys.Env != `test` {
		firewallsvc.ForwardSvc.StartPortMonitor()
	}

	return func() {
		e.NoRoute(frontend.New(frontend.Params{FS: s.Assets}))
	}
}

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
	// 容器管理（新前端 manager/docker 页面依赖：容器/镜像/网络/卷 + 配置导出）
	dockerhandler.New(dockersvc.Svc).Register(authed.Group(`/manager/docker`))
	// 容器 WebSocket 终端（浏览器 WS 无法携带 Authorization 头，由一次性票据鉴权；
	// 仍置于 EntranceGuard 之后维持安全入口约束）
	dockerhandler.New(dockersvc.Svc).RegisterPublic(api.Group(`/manager/docker`))
	// 定时任务（宿主机 crontab 管理：用户 crontab / /etc/crontab / /etc/cron.d）
	cronhandler.New().Register(authed.Group(`/cron`))
}

// registerHostToolRoutes 装配宿主机工具域：文件管理、系统服务、系统设置、
// 数据库管理与资产包导入导出。
//
// api 为仅过 EntranceGuard 的免登录链：浏览器 WebSocket 带不了 Authorization 头，
// 终端类端点（容器 / 数据库）只能挂在这条链上并改由一次性票据鉴权。
func registerHostToolRoutes(authed, api *gin.RouterGroup) {
	// 文件管理（新前端 manager/file 页面依赖：浏览/读写/上传下载/压缩解压/权限）
	filehandler.New(filesvc.Svc).Register(authed.Group(`/manager/file`))
	// 系统服务管理（新前端 manager/services 页面依赖：nginx/caddy 等服务状态与生命周期）
	serviceshandler.New().Register(authed.Group(`/manager/services`))
	// 系统设置（新前端 manager/settings 页面依赖：当前提供自定义 DNS 设置组）
	settingshandler.New().Register(authed.Group(`/manager/settings`))
	// 数据库管理（新前端 manager/database 页面依赖：实例/库/账号/授权/备份恢复）
	databasehandler.New(dbsvc.Svc).Register(authed.Group(`/manager/database`))
	// 数据库实例 WebSocket 终端（一次性票据鉴权；仍受安全入口约束）
	databasehandler.New(dbsvc.Svc).RegisterTerminalWS(api.Group(`/manager/database`))
	// 资产包导入导出（JSON，引用校验 + 按 uuid 幂等 upsert）
	assetpackhandler.New(assetpacksvc.New()).Register(authed.Group(`/assetpack`))
}

// bootProxyStack 代理栈启动副作用：测试环境关闭即时写盘，其余环境拉起
// 站点扫描同步与 SSH 守护后台循环（均不阻塞启动）。
func bootProxyStack(cfg *config.Config) {
	if cfg.Sys.Env == "test" {
		// 测试环境关闭即时写盘：建站 / 启停不得触碰本机真实 Web 服务配置
		proxysvc.SetDiskApply(false)
		return
	}
	// 启动扫描同步：解析已安装 Web 服务的站点片段目录，外部创建的站点自动
	// 入库纳管、配置文件已消失的记录清理（库与磁盘双向同步，后台执行不阻塞启动）
	go proxysvc.New().SyncSitesSilently()
	// SSH 守护随面板启动恢复：开关已开启时在面板进程内拉起监控循环
	// （守护内置为面板功能模块，监控周期复用库 RunOnce，无独立 systemd 服务）
	go sshguardsvc.Boot()
}

// registerHostRemoteRoutes 注册宿主机远程访问路由（终端 + 桌面）。
//
// 两者共用同一套模型：登录态签票 → 一次性票据建 WS → 服务端泵接，
// 准入复用 [terminal] allow_ips。桌面链路为
// 浏览器 WS ⇄ 面板协议桥 ⇄ guacd(4822) ⇄ 本机 x11vnc(5900) ⇄ X11 桌面。
func registerHostRemoteRoutes(authed, api *gin.RouterGroup) {
	sshH := sshhandler.New()
	sshH.Register(authed.Group(`/ssh`))
	sshH.RegisterPublic(api.Group(`/ssh`))
	desktopH := desktophandler.New()
	desktopH.Register(authed.Group(`/desktop`))
	desktopH.RegisterPublic(api.Group(`/desktop`))
}

// registerCertAndDNSServices 装配证书与 DNS 相关域：
// 证书续期 + 站点重载桥接、DNS 凭据校验/记录源桥接、连接状态定时检测。
func registerCertAndDNSServices(authed *gin.RouterGroup) {
	certificateH := certificatehandler.New(sslsvc.NewService())
	// 证书续期联动面板 HTTPS：面板 TLS 绑定的资产续期后自动重导（选择资产
	// 导入时记录绑定，见 service/settings/tls_assets.go；注入模式同上）
	sslsvc.RefreshPanelTLSCert = settingssvc.SyncTlsAssetIfBound
	certificateH.Register(authed.Group(`/certificate`))
	sslsvc.StartRenewer()
	// 证书续期成功后自动重载绑定站点：ssl 包反向依赖 proxy（proxy → webserver →
	// configsync → ssl）会形成包循环，此处桥接注入实现（与 DNS 凭据校验桥接同模式）
	sslsvc.ReloadSitesForCert = proxysvc.New().ReloadSitesByCert
	// DNS 账号「测试连接」：注入 acme 适配层的凭据校验实现（dnsaccount 包
	// 反向依赖 acme 会形成包循环，此处桥接）
	dnsaccountsvc.RegisterCredentialVerifier(sslacme.VerifyFromAccount)
	// DNS 解析记录（云平台源）：注入 acme 适配层的厂商记录列表器构建器（同上桥接模式）
	dnsaccountsvc.RegisterRecordSourceFactory(sslacme.NewRecordSource)
	// DNS 账号连接状态后台定时检测：复用同一凭据校验实现，
	// 开关与周期由「DNS 账号」页保存（KV system.dns_conn_check），默认关闭
	dnsaccountsvc.GlobalConnScheduler.Start()
}
