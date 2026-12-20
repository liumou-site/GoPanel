// Package server 装配 gin 引擎：路由、中间件、启动与优雅退出。
//
// 替换对象：webcore 的 httpserver、echo、registry/route。
// 选型：gin（gin-gonic/gin，用户指定）。
//
// 文件分工：
//   - server.go          引擎创建、信任代理、全局中间件链、Server 构造（New）
//   - routes.go          业务路由装配（按域注册 + 免登录 WS 入口）
//   - frontend_assets.go SPA 资源注入（函数式选项与分层文件系统）
//   - server_run.go      启动与优雅退出
package server

import (
	"io/fs"
	"net"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	rbacsvc "cnb.cool/liumou178/GoPanel/internal/service/rbac"
	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"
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
	// Upstream 上游业务服务（对外只为优雅退出排空它的异步探活）
	Upstream *upsvc.Service
	// RBAC 授权服务（策略装载失败时 RBACErr 非 nil，由启动编排拒绝继续）
	RBAC *rbacsvc.Service
	// RBACErr RBAC 初始化错误（非 nil 时所有登录态请求都会被拒绝）
	RBACErr error
}

// New 创建 Server：创建引擎、装配全局中间件链，再委托 routes.go 注册业务路由。
// opts 注入入口侧依赖（当前为 SPA 资源，见 frontend_assets.go）。
// sanitizeTrustedProxies 清洗可信代理配置：只保留合法 IP / CIDR，并拒绝
// 0.0.0.0/0、::/0 这类等价于「信任任意对端」的网段——一旦接受，任意客户端
// 都可用 X-Forwarded-For 伪造来源 IP，登录失败锁定与 IP 白名单随之失效（SEC-10）。
func sanitizeTrustedProxies(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if strings.Compare(item, ``) == 0 {
			continue
		}
		if _, network, err := net.ParseCIDR(item); err == nil {
			if ones, bits := network.Mask.Size(); bits > 0 && ones == 0 {
				continue // 通配网段（0.0.0.0/0、::/0）拒绝
			}
			out = append(out, item)
			continue
		}
		ip := net.ParseIP(item)
		if ip == nil || ip.IsUnspecified() {
			continue // 非法项 / 0.0.0.0 / :: 拒绝
		}
		out = append(out, item)
	}
	return out
}

func New(cfg *config.Config, opts ...Option) *Server {
	if !strings.EqualFold(cfg.Sys.Env, "dev") {
		gin.SetMode(gin.ReleaseMode)
	}
	e := gin.New()
	// multipart 解析的内存上限：超出部分落临时文件（默认 32MB，收紧以降低内存峰值）。
	// 真正的请求体总量由 middleware.BodyLimit 兜底。
	e.MaxMultipartMemory = 8 << 20
	// 信任代理配置：默认不信任任何代理头——X-Forwarded-For 可被任意伪造，
	// 若信任它则 IP 白名单与登录失败锁定都能被伪造头绕过，ClientIP 一律
	// 取对端地址；反向代理部署时通过 GOPANEL_TRUSTED_PROXIES 指定可信
	// 代理网段（逗号分隔，如 127.0.0.1/32,10.0.0.0/8），仅这些代理写入的
	// XFF 才会被采信。
	if trusted := strings.TrimSpace(os.Getenv(`GOPANEL_TRUSTED_PROXIES`)); strings.Compare(trusted, ``) != 0 {
		proxies := strings.Split(trusted, `,`)
		kept := sanitizeTrustedProxies(proxies)
		if len(kept) == 0 {
			logger.Warn(`GOPANEL_TRUSTED_PROXIES 无有效代理网段（已拒绝通配/非法项），回退为不信任任何代理`, zap.Strings(`proxies`, proxies))
			_ = e.SetTrustedProxies(nil)
		} else if err := e.SetTrustedProxies(kept); err != nil {
			logger.Warn(`GOPANEL_TRUSTED_PROXIES 配置非法，回退为不信任任何代理`, zap.Strings(`proxies`, kept), zap.Error(err))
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
	// 请求体上限：JSON/表单 8MB，multipart 4GB（单文件上限仍由业务层约束）
	e.Use(middleware.BodyLimit(middleware.DefaultJSONBodyLimit, middleware.DefaultMultipartBodyLimit))
	// 响应压缩（gzip）：SPA 产物与 JSON 接口在远端访问时的主要带宽开销
	e.Use(middleware.Compress())
	// 请求追踪：每个请求透传或生成 X-Request-ID（响应头回传 + 注入标准信封 request_id）
	e.Use(requestid.Middleware())
	// 标准响应库错误日志的宿主字段注入：client_ip / user_agent / 错误链根因 detail
	middleware.SetupResponseLogFields()
	e.Use(middleware.ErrorLog())
	e.Use(middleware.CORS())
	e.Use(middleware.MaintenanceGuard())
	// 访问 URL 白名单：开启后仅白名单 Host 与回环地址可访问（其余来源 403）。
	// 置于全局链：静态资源、登录页、业务接口一体拦截；/healthz 豁免。
	e.Use(middleware.HostAllowlist())

	auth.SetUserStateVerifier(user.New().AuthState)
	s := &Server{
		Engine:   e,
		Sessions: auth.NewSessionManager(cfg.Server.CookieSecure),
		Tokens:   auth.NewTokenManager(auth.DefaultTokenTTL),
	}
	// RBAC 必须使用已迁移的数据库初始化：内置 admin 角色、存量账号补绑与
	// 策略装载都在这里完成。初始化失败不静默降级为「全放行」，而是记录错误
	// 并让 Authz 走 fail-closed；入口编排看到 RBACErr 会拒绝启动。
	s.RBAC, s.RBACErr = rbacsvc.New()
	if s.RBACErr != nil {
		logger.Error(`RBAC 初始化失败，登录态请求将全部拒绝`, zap.Error(s.RBACErr))
	}
	applyOptions(s, opts)
	e.Use(middleware.Session(s.Sessions))
	e.Use(middleware.IPWhitelist())
	// 操作日志采集：必须挂在会话之后（读得到登录态），且只记写方法与
	// 登录/拦截事件；异步落库，不给业务请求增加数据库往返。
	e.Use(middleware.OperationLog())

	// 业务路由装配见 routes.go（按域注册，随迁移逐步增加）。
	// 免登录兜底最后挂：gin 只有一条 NoRoute，晚挂覆盖早挂。
	noRoute := registerRoutes(e, cfg, s)

	e.GET(`/healthz`, healthz)
	noRoute()
	return s
}

// 服务启动与优雅退出见 server_run.go。
