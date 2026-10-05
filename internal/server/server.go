// Package server 装配 gin 引擎：路由、中间件、启动与优雅退出。
//
// 替换对象：webcore 的 httpserver、echo、registry/route。
// 选型：gin（gin-gonic/gin，用户指定）。
package server

import (
	"io/fs"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"cnb.cool/liumou.site/GoPanel/internal/auth"
	"cnb.cool/liumou.site/GoPanel/internal/config"
	assetpackhandler "cnb.cool/liumou.site/GoPanel/internal/handler/assetpack"
	authhandler "cnb.cool/liumou.site/GoPanel/internal/handler/auth"
	backuphandler "cnb.cool/liumou.site/GoPanel/internal/handler/backup"
	bastionhandler "cnb.cool/liumou.site/GoPanel/internal/handler/bastion"
	certificatehandler "cnb.cool/liumou.site/GoPanel/internal/handler/certificate"
	configpathhandler "cnb.cool/liumou.site/GoPanel/internal/handler/configpath"
	configsynchandler "cnb.cool/liumou.site/GoPanel/internal/handler/configsync"
	corshandler "cnb.cool/liumou.site/GoPanel/internal/handler/cors"
	cronhandler "cnb.cool/liumou.site/GoPanel/internal/handler/cron"
	dashboardhandler "cnb.cool/liumou.site/GoPanel/internal/handler/dashboard"
	databasehandler "cnb.cool/liumou.site/GoPanel/internal/handler/database"
	dnsaccounthandler "cnb.cool/liumou.site/GoPanel/internal/handler/dnsaccount"
	dnslinkhandler "cnb.cool/liumou.site/GoPanel/internal/handler/dnslink"
	dockerhandler "cnb.cool/liumou.site/GoPanel/internal/handler/docker"
	filehandler "cnb.cool/liumou.site/GoPanel/internal/handler/file"
	firewallhandler "cnb.cool/liumou.site/GoPanel/internal/handler/firewall"
	frontend "cnb.cool/liumou.site/GoPanel/internal/handler/frontend"
	hostallowlisthandler "cnb.cool/liumou.site/GoPanel/internal/handler/hostallowlist"
	hostnodehandler "cnb.cool/liumou.site/GoPanel/internal/handler/hostnode"
	ipwhitelisthandler "cnb.cool/liumou.site/GoPanel/internal/handler/ipwhitelist"
	loginlockhandler "cnb.cool/liumou.site/GoPanel/internal/handler/loginlock"
	notifyhandler "cnb.cool/liumou.site/GoPanel/internal/handler/notify"
	porthandler "cnb.cool/liumou.site/GoPanel/internal/handler/port"
	proxyhandler "cnb.cool/liumou.site/GoPanel/internal/handler/proxy"
	safeentryhandler "cnb.cool/liumou.site/GoPanel/internal/handler/safeentry"
	serviceshandler "cnb.cool/liumou.site/GoPanel/internal/handler/services"
	settingshandler "cnb.cool/liumou.site/GoPanel/internal/handler/settings"
	"cnb.cool/liumou.site/GoPanel/internal/handler/setup"
	sshhandler "cnb.cool/liumou.site/GoPanel/internal/handler/ssh"
	storehandler "cnb.cool/liumou.site/GoPanel/internal/handler/store"
	sysinfohandler "cnb.cool/liumou.site/GoPanel/internal/handler/sysinfo"
	taskhandler "cnb.cool/liumou.site/GoPanel/internal/handler/task"
	upgradehandler "cnb.cool/liumou.site/GoPanel/internal/handler/upgrade"
	upstreamhandler "cnb.cool/liumou.site/GoPanel/internal/handler/upstream"
	userhandler "cnb.cool/liumou.site/GoPanel/internal/handler/user"
	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	"cnb.cool/liumou.site/GoPanel/internal/middleware"
	"cnb.cool/liumou.site/GoPanel/internal/repository/user"
	"cnb.cool/liumou.site/GoPanel/internal/requestid"
	assetpacksvc "cnb.cool/liumou.site/GoPanel/internal/service/assetpack"
	authsvc "cnb.cool/liumou.site/GoPanel/internal/service/auth"
	bastionsvc "cnb.cool/liumou.site/GoPanel/internal/service/bastion"
	dashboardsvc "cnb.cool/liumou.site/GoPanel/internal/service/dashboard"
	dbsvc "cnb.cool/liumou.site/GoPanel/internal/service/database"
	dnsaccountsvc "cnb.cool/liumou.site/GoPanel/internal/service/dnsaccount"
	dockersvc "cnb.cool/liumou.site/GoPanel/internal/service/docker"
	filesvc "cnb.cool/liumou.site/GoPanel/internal/service/file"
	firewallsvc "cnb.cool/liumou.site/GoPanel/internal/service/firewall"
	hostnodesvc "cnb.cool/liumou.site/GoPanel/internal/service/hostnode"
	portsvc "cnb.cool/liumou.site/GoPanel/internal/service/port"
	proxysvc "cnb.cool/liumou.site/GoPanel/internal/service/proxy"
	setupsvc "cnb.cool/liumou.site/GoPanel/internal/service/setup"
	sshguardsvc "cnb.cool/liumou.site/GoPanel/internal/service/sshguard"
	sslsvc "cnb.cool/liumou.site/GoPanel/internal/service/ssl"
	sslacme "cnb.cool/liumou.site/GoPanel/internal/service/ssl/acme"
	storeSvc "cnb.cool/liumou.site/GoPanel/internal/service/store"
	configsyncsvc "cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/configsync"
	sysinfosvc "cnb.cool/liumou.site/GoPanel/internal/service/sysinfo"
	tasksvc "cnb.cool/liumou.site/GoPanel/internal/service/task"
	upgradesvc "cnb.cool/liumou.site/GoPanel/internal/service/upgrade"
	upsvc "cnb.cool/liumou.site/GoPanel/internal/service/upstream"
	usersvc "cnb.cool/liumou.site/GoPanel/internal/service/user"
)

// Server 聚合 gin 引擎与共享依赖。
type Server struct {
	// Engine gin 路由引擎（挂载中间件与全部业务路由）
	Engine *gin.Engine
	// Sessions scs 会话管理器（登录态）
	Sessions *auth.SessionManager
	// Tokens Bearer 令牌管理器（与会话双通道鉴权）
	Tokens *auth.TokenManager
	// Assets SPA 资源文件系统（入口经 WithAssets 注入；nil 时前端路由 404）
	Assets fs.FS
}

// New 创建 Server：装配中间件并注册基础路由。
// opts 注入入口侧依赖（当前为 SPA 资源，见 frontend_assets.go）。
func New(cfg *config.Config, opts ...Option) *Server {
	if cfg.Sys.Env != "dev" {
		gin.SetMode(gin.ReleaseMode)
	}
	e := gin.New()
	// 信任代理配置：默认不信任任何代理头——X-Forwarded-For 可被任意伪造，
	// 若信任它则 IP 白名单与登录失败锁定都能被伪造头绕过，ClientIP 一律
	// 取对端地址；反向代理部署时通过 GOPANEL_TRUSTED_PROXIES 指定可信
	// 代理网段（逗号分隔，如 127.0.0.1/32,10.0.0.0/8），仅这些代理写入的
	// XFF 才会被采信。
	if trusted := strings.TrimSpace(os.Getenv(`GOPANEL_TRUSTED_PROXIES`)); trusted != `` {
		proxies := strings.Split(trusted, `,`)
		for i := range proxies {
			proxies[i] = strings.TrimSpace(proxies[i])
		}
		if err := e.SetTrustedProxies(proxies); err != nil {
			logger.Warn(`GOPANEL_TRUSTED_PROXIES 配置非法，回退为不信任任何代理`, zap.Strings(`proxies`, proxies), zap.Error(err))
			_ = e.SetTrustedProxies(nil)
		}
	} else if err := e.SetTrustedProxies(nil); err != nil {
		logger.Warn(`设置不信任代理失败`, zap.Error(err))
	}
	// 访问日志与 panic 恢复走 zap 结构化输出（取代 gin 默认文本日志），
	// 可按 request_id 与业务错误日志、响应信封互相关联
	e.Use(middleware.AccessLog(), middleware.PanicRecovery())
	// 安全响应头（nosniff / 防框架 / HSTS 等）
	e.Use(middleware.SecureHeaders())
	// 请求追踪：每个请求透传或生成 X-Request-ID（响应头回传 + 注入标准信封 request_id）
	e.Use(requestid.Middleware())
	e.Use(middleware.ErrorLog())
	e.Use(middleware.CORS())
	// 访问 URL 白名单：开启后仅白名单 Host 与回环地址可访问（其余来源 403）。
	// 置于全局链：静态资源、登录页、业务接口一体拦截；/healthz 豁免。
	e.Use(middleware.HostAllowlist())

	s := &Server{
		Engine:   e,
		Sessions: auth.NewSessionManager(cfg.Server.CookieSecure),
		Tokens:   auth.NewTokenManager(auth.DefaultTokenTTL),
	}
	applyOptions(s, opts)
	e.Use(middleware.Session(s.Sessions))
	e.Use(middleware.IPWhitelist())

	// 业务路由装配（按域注册，随迁移逐步增加）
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
	if cfg.Sys.Env == "test" {
		// 测试环境关闭即时写盘：建站 / 启停不得触碰本机真实 Web 服务配置
		proxysvc.SetDiskApply(false)
	} else {
		// 启动扫描同步：解析已安装 Web 服务的站点片段目录，外部创建的站点自动
		// 入库纳管、配置文件已消失的记录清理（库与磁盘双向同步，后台执行不阻塞启动）
		go proxysvc.New().SyncSitesSilently()
		// SSH 守护随面板启动恢复：开关已开启时在面板进程内拉起监控循环
		// （守护内置为面板功能模块，监控周期复用库 RunOnce，无独立 systemd 服务）
		go sshguardsvc.Boot()
	}
	hostnodeH := hostnodehandler.New(hostnodesvc.New())
	hostnodeH.Register(authed.Group(`/hostnode`))
	hostnodesvc.New().StartMonitor()
	certificateH := certificatehandler.New(sslsvc.NewService())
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
	// 任务中心：应用安装等后台任务；启动时把遗留的运行中任务置为失败
	taskhandler.New(tasksvc.Svc).Register(authed.Group(`/tasks`))
	tasksvc.Svc.Recover()
	sshH := sshhandler.New()
	sshH.Register(authed.Group(`/ssh`))
	// 宿主机 WebSocket 终端（面板直接 fork PTY 运行本机 Shell，不依赖 sshd；
	// 浏览器 WS 无法携带 Authorization 头，由一次性票据鉴权；仍置于
	// EntranceGuard 之后维持安全入口约束）
	sshH.RegisterPublic(api.Group(`/ssh`))
	dnsH := dnsaccounthandler.New(dnsaccountsvc.NewService())
	dnsH.Register(authed.Group(`/dnsaccount`))
	storehandler.New(storeSvc.StoreSvc).Register(authed.Group(`/store`))
	firewallhandler.New(firewallsvc.FirewallSvc).Register(authed.Group(`/firewall`))
	porthandler.New(portsvc.PortSvc).Register(authed.Group(`/port`))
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
	configpathhandler.New().Register(authed.Group(`/config-path`))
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
	// 文件管理（新前端 manager/file 页面依赖：浏览/读写/上传下载/压缩解压/权限）
	filehandler.New(filesvc.Svc).Register(authed.Group(`/manager/file`))
	// 系统服务管理（新前端 manager/services 页面依赖：nginx/caddy 等服务状态与生命周期）
	serviceshandler.New().Register(authed.Group(`/manager/services`))
	// 系统设置（新前端 manager/settings 页面依赖：当前提供自定义 DNS 设置组）
	settingshandler.New().Register(authed.Group(`/manager/settings`))
	// 数据库管理（新前端 manager/database 页面依赖：实例/库/账号/授权/备份恢复）
	databasehandler.New(dbsvc.Svc).Register(authed.Group(`/manager/database`))
	// 资产包导入导出（JSON，引用校验 + 按 uuid 幂等 upsert）
	assetpackhandler.New(assetpacksvc.New()).Register(authed.Group(`/assetpack`))

	e.GET("/healthz", healthz)
	e.NoRoute(frontend.New(frontend.Params{FS: s.Assets}))
	return s
}

// 服务启动与优雅退出见 server_run.go。
