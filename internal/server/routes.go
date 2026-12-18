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
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"cnb.cool/liumou178/GoPanel/internal/config"
	authhandler "cnb.cool/liumou178/GoPanel/internal/handler/auth"
	bastionhandler "cnb.cool/liumou178/GoPanel/internal/handler/bastion"
	configpathhandler "cnb.cool/liumou178/GoPanel/internal/handler/configpath"
	corshandler "cnb.cool/liumou178/GoPanel/internal/handler/cors"
	dashboardhandler "cnb.cool/liumou178/GoPanel/internal/handler/dashboard"
	desktophandler "cnb.cool/liumou178/GoPanel/internal/handler/desktop"
	dnsaccounthandler "cnb.cool/liumou178/GoPanel/internal/handler/dnsaccount"
	firewallhandler "cnb.cool/liumou178/GoPanel/internal/handler/firewall"
	frontend "cnb.cool/liumou178/GoPanel/internal/handler/frontend"
	hostnodehandler "cnb.cool/liumou178/GoPanel/internal/handler/hostnode"
	loginlockhandler "cnb.cool/liumou178/GoPanel/internal/handler/loginlock"
	notifyhandler "cnb.cool/liumou178/GoPanel/internal/handler/notify"
	operationloghandler "cnb.cool/liumou178/GoPanel/internal/handler/operationlog"
	porthandler "cnb.cool/liumou178/GoPanel/internal/handler/port"
	proxyhandler "cnb.cool/liumou178/GoPanel/internal/handler/proxy"
	routehandler "cnb.cool/liumou178/GoPanel/internal/handler/route"
	safeentryhandler "cnb.cool/liumou178/GoPanel/internal/handler/safeentry"
	"cnb.cool/liumou178/GoPanel/internal/handler/setup"
	sshhandler "cnb.cool/liumou178/GoPanel/internal/handler/ssh"
	storehandler "cnb.cool/liumou178/GoPanel/internal/handler/store"
	sysinfohandler "cnb.cool/liumou178/GoPanel/internal/handler/sysinfo"
	systemcheckhandler "cnb.cool/liumou178/GoPanel/internal/handler/systemcheck"
	taskhandler "cnb.cool/liumou178/GoPanel/internal/handler/task"
	upgradehandler "cnb.cool/liumou178/GoPanel/internal/handler/upgrade"
	upstreamhandler "cnb.cool/liumou178/GoPanel/internal/handler/upstream"
	userhandler "cnb.cool/liumou178/GoPanel/internal/handler/user"
	virushandler "cnb.cool/liumou178/GoPanel/internal/handler/virus"
	wafhandler "cnb.cool/liumou178/GoPanel/internal/handler/waf"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	authsvc "cnb.cool/liumou178/GoPanel/internal/service/auth"
	bastionsvc "cnb.cool/liumou178/GoPanel/internal/service/bastion"
	dashboardsvc "cnb.cool/liumou178/GoPanel/internal/service/dashboard"
	dnsaccountsvc "cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	filesvc "cnb.cool/liumou178/GoPanel/internal/service/file"
	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	notifysvc "cnb.cool/liumou178/GoPanel/internal/service/notify"
	operationlogsvc "cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	portsvc "cnb.cool/liumou178/GoPanel/internal/service/port"
	proxysvc "cnb.cool/liumou178/GoPanel/internal/service/proxy"
	routesvc "cnb.cool/liumou178/GoPanel/internal/service/route"
	runnerdeploysvc "cnb.cool/liumou178/GoPanel/internal/service/runnerdeploy"
	setupsvc "cnb.cool/liumou178/GoPanel/internal/service/setup"
	sshguardsvc "cnb.cool/liumou178/GoPanel/internal/service/sshguard"
	storeSvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	upgradesvc "cnb.cool/liumou178/GoPanel/internal/service/upgrade"
	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"
	usersvc "cnb.cool/liumou178/GoPanel/internal/service/user"
	virussvc "cnb.cool/liumou178/GoPanel/internal/service/virus"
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
	users, usersSvc := newUserStack()
	authH := authhandler.New(authhandler.NewParams{
		Login: authsvc.NewLogin(users), Session: s.Sessions, Tokens: s.Tokens,
		Captcha: auth.NewCaptcha(), Setup: setupsvc.New(users), Cfg: cfg,
	})
	// 安全入口中间件：启用时除白名单（/api/auth/entry、/api/auth/safe-entry-guide）外，
	// 所有 /api 请求必须携带 EntranceCode 头 / SecurityEntrance Cookie（base64），
	// 不一致直接 401 拦截（不暴露实际入口路径）
	api := e.Group(`/api`, middleware.EntranceGuard())
	authH.Register(api)

	registerSetupRoutes(api, users)

	// 登录态业务域（随迁移逐步增加）：先认证、再授权、最后业务 handler。
	// 挂在 api 组下而不是另起 e.Group，保证安全入口校验同样覆盖登录态接口；
	// 之前的 e.Group 写法会让 authed 链绕过 EntranceGuard。
	authRequired := middleware.AuthRequired(s.Sessions, s.Tokens)
	// 身份自服务：/user/info 与 /user/password 只操作当前登录账号本身，
	// 不能要求角色先具备 user 资源权限——否则任何只读/业务角色登录后连
	// 自己的角色都读不到，前端初始化直接 403。认证必须有，RBAC 不参与。
	self := api.Group(``, authRequired, middleware.APIKeyGuard())
	userhandler.New(usersSvc).Register(self.Group(`/user`))

	// 业务域：认证之后叠加 RBAC 授权。
	authed := api.Group(``, authRequired, middleware.APIKeyGuard())
	authed.Use(middleware.Authz(s.RBAC))
	// 首页资源统计（新前端 manager/dashboard 首页依赖）。
	// 仪表盘服务实例提到外面：首页体检卡片（/dashboard/check）需要注入
	// 多主机节点能力，而节点服务在下面才创建，故延后到该处再装配。
	dashboardSvc := dashboardsvc.New()
	dashboardhandler.New(dashboardSvc).Register(authed.Group(`/dashboard`))
	// 安全入口管理（新前端 manager/safe_entry 页面依赖）
	safeentryhandler.New().Register(authed.Group(`/manager/safe_entry`))
	upstreamSvc := upsvc.New()
	// 交给 Server：优雅退出时先排空节点创建后的异步探活，再关库
	s.Upstream = upstreamSvc
	// 上游健康检测后台巡检：面板启动即开始不间断检测启用状态的上游
	upstreamSvc.StartHealthLoop()
	upstreamH := upstreamhandler.New(upstreamSvc)
	upstreamH.Register(authed.Group(`/upstream`))
	bootStoreAndRunnerBackground()
	proxyH := proxyhandler.New(proxysvc.New())
	proxyH.Register(authed.Group(`/proxy`))
	bootProxyStack(cfg)
	// 主机节点：主节点侧管理受管节点（CRUD / 在线探测 / 令牌签发）。
	// 实例在 hostnode 业务域、周期监控与资源反代网关之间共享，
	// 避免同一份节点数据被两份服务实例各持一套缓存/监控。
	hostNodes := hostnodesvc.New()
	hostnodehandler.New(hostNodes).Register(authed.Group(`/hostnode`))
	// 首页体检总分卡片的数据源：与体检页 /system/check/nodes 共用同一份汇总
	// （service/systemcheck/overview.go），避免两处各算一遍导致数字对不上
	dashboardSvc.SetNodes(hostNodes.CheckNodeLister())
	// 体检快照定期刷新（每小时）：首页默认展示上一次结果、不随访问触发采集，
	// 由这条后台循环保证快照不会长期停留在旧结论（启动时过期才补采）。
	systemchecksvc.StartAutoRefresh(hostNodes.CheckNodeLister())
	hostNodes.StartMonitor()
	// 通知中心多节点判定：存在受管节点时前端为消息显示节点标签
	// （hostnode 域与 notify 域不能互相 import，经注入解耦，同 SetChildNodeChecker 模式）
	notifysvc.Svc.SetMultiNodeChecker(hostNodes.HasManaged)
	registerCertAndDNSServices(authed)
	// 任务中心：应用安装等后台任务；启动时把遗留的运行中任务置为失败
	registerTaskRoutes(authed, api)
	// 备份中心与 Docker 概览缓存的后台循环（测试环境跳过）
	bootBackgroundLoops(cfg)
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
	// 病毒扫描（ClamAV）：路由 / 上传扫描钩子 / 每日定时扫描
	registerVirus(authed, cfg.Sys.Env)
	// 系统路由管理（内核路由表 / 策略路由读写：默认网关、静态路由、按源选路）
	routehandler.New(routesvc.Svc).Register(authed.Group(`/route`))
	// 宿主机运行信息（含实时指标 WebSocket 流：浏览器 WS 无法携带 Authorization 头，
	// 由一次性票据鉴权；WS 路由仍置于 EntranceGuard 之后维持安全入口约束）
	sysinfoH := sysinfohandler.New(sysinfosvc.SysInfoSvc)
	sysinfoH.Register(authed.Group(`/system`))
	sysinfoH.RegisterPublic(api.Group(`/system`))
	// 宿主机体检（挂载持久化 / 防火墙 / 磁盘 / inode / ESP，纯只读）。
	// 注入 hostNodes 是为了 /system/check/nodes 多节点总览：主节点逐节点取
	// 各受管节点自己的 /system/check，口径与节点自身页面完全一致。
	systemcheckhandler.NewWithNodes(hostNodes.CheckNodeLister()).Register(authed.Group(`/system`))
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
	registerAIPlatformRoutes(authed, e)
	registerHostToolRoutes(authed, api)

	// 多主机节点：子节点 agent 协议 + 资源域白名单 + 主节点资源反代网关
	// （链接线与白名单见 routes_agent.go）
	registerAgentAndNodeGateway(e, authed, hostNodes, cfg)

	bootFirewallBackground(cfg)

	return func() {
		e.NoRoute(frontend.New(frontend.Params{FS: s.Assets}))
	}
}

// bootStoreAndRunnerBackground 启动应用商店、自动更新与 runner-go 接入的后台循环。
func bootStoreAndRunnerBackground() {
	// GitHub 加速站点健康巡检：与上游节点巡检独立，间隔取 github_accel 设置
	storeSvc.StartSiteHealthLoop()
	// 应用自动更新后台循环：按周期检查可更新应用并自动升级
	storeSvc.StartStoreAutoUpdateLoop()
	// runner-go 部署端接入：已启用时恢复注册 / 心跳 / 任务领取
	runnerdeploysvc.StartIfEnabled()
}

// registerTaskRoutes 装配任务中心：登录态管理与公开产物下载。
//
// 产物下载走公开路由 + 登录态签发的短时效票据（原生下载带不了
// Authorization 头）；启动时把遗留的运行中任务置为失败。
func registerTaskRoutes(authed, api *gin.RouterGroup) {
	taskH := taskhandler.New(tasksvc.Svc)
	taskH.Register(authed.Group(`/tasks`))
	taskH.RegisterPublic(api.Group(`/tasks`))
	tasksvc.Svc.Recover()
}

// newUserStack 构造函数共享同一份用户仓储：登录（service/auth）、安装
// （service/setup）与用户域 service 必须走同一份数据访问（ISSUE #213）。
func newUserStack() (*user.Repo, *usersvc.Service) {
	users := user.New()
	return users, usersvc.New(users)
}

// registerSetupRoutes 安装向导公开入口：/api/setup/state、/api/setup/admin
// 与 /api/progress。与前端 client.ts 的 baseURL(/api) 对齐；ISSUE #161 前
// 注册在裸 /setup 下，导致前端 POST /api/setup/admin 全部 404。
func registerSetupRoutes(api *gin.RouterGroup, users *user.Repo) {
	setupH := setup.New(setupsvc.New(users))
	setupH.Register(api)
	// 安装进度轮询（前端 Setup 向导在提交管理员后轮询 /api/progress）
	api.GET(`/progress`, setupH.Progress)
}

// bootProxyStack 代理栈启动副作用：测试环境关闭即时写盘，其余环境拉起
// 站点扫描同步与 SSH 守护后台循环（均不阻塞启动）。
func bootProxyStack(cfg *config.Config) {
	if strings.EqualFold(cfg.Sys.Env, "test") {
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
	desktopH.RegisterSetup(authed.Group(`/desktop`))
}

// registerVirus 挂载病毒扫描域：REST 路由、上传即时扫描钩子与每日定时扫描。
//
// 上传扫描走 service/file 的函数钩子注入，避免 file 与 virus 两个 service 包
// 相互 import 形成环。
func registerVirus(authed *gin.RouterGroup, env string) {
	virushandler.New(virussvc.Svc).Register(authed.Group(`/virus`))
	filesvc.SetUploadScanner(virussvc.Svc.InspectUpload)
	// 每日定时扫描（测试环境不启动后台循环）
	virussvc.Svc.StartScheduler(env)
	// 启动后自动扫描商店应用安装目录（磁盘枚举，重装面板后安装记录丢失仍可用）
	virussvc.Svc.StartAppDirScan(env)
}
