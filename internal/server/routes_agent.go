// routes_agent.go 子节点 agent 协议、资源域白名单与主节点资源反代网关的装配。
//
// 与 routes.go 分离的原因同 routes.go 与 server.go 分离：单文件有行数上限，
// 而这条链是「多主机节点」这一整块功能的入口，混进 registerRoutes 会淹没主线。
//
// 三条链路，鉴权语义完全不同（安全边界都在中间件上）：
//
//	authed   /api/node/*       主节点反代网关（会话登录）——把请求转给受管节点
//	authed   /api/nodeagent/*  子节点本机接入配置（会话登录）——面板自身功能
//	agent    /api/agent/*      agent 协议 + 资源域白名单（X-Node-Token）
//	join     /api/agent/register  节点自助注册（X-Node-Token，RegisterJoin）
//
// agent 链刻意**不挂在 api 组的 EntranceGuard 之后**：主节点不可能持有子节点的
// 安全入口路径，这条链的鉴权完全由节点令牌承担（强度等价：32 字节随机 + 常数时间比对）。
// register 同理：注册动作发生在「节点还没有任何身份」的时刻，只能凭注册令牌入场。
package server

import (
	"github.com/gin-gonic/gin"

	certificatehandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/certificate"
	cronhandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/cron"
	databasehandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/database"
	dnsaccounthandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/dnsaccount"
	dnslinkhandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/dnslink"
	dockerhandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/docker"
	filehandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/file"
	firewallhandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/firewall"
	hostnodehandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/hostnode"
	nodeagenthandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/nodeagent"
	nodegatewayhandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/nodegateway"
	porthandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/port"
	proxyhandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/proxy"
	routehandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/route"
	serviceshandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/services"
	sysinfohandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/sysinfo"
	upstreamhandler "cnb.cool/liumou_site/Panel/GoPanel/internal/handler/upstream"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/middleware"
	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"
	dbsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/database"
	dnsaccountsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/dnsaccount"
	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"
	filesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/file"
	firewallsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/firewall"
	hostnodesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/hostnode"
	nodeagentsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/nodeagent"
	nodegatewaysvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/nodegateway"
	portsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/port"
	proxysvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/proxy"
	routesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/route"
	sslsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/ssl"
	sysinfosvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/sysinfo"
	upsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/upstream"
)

// registerAgentAndNodeGateway 装配多主机节点链路。
//
// hosts 为主节点侧共享的节点服务实例（与 hostnode 业务域、周期监控共用同一份，
// 避免 monitor 与手动探测落在两份实例上）。
func registerAgentAndNodeGateway(e *gin.Engine, authed *gin.RouterGroup, hosts *hostnodesvc.Service) {
	agents := nodeagentsvc.New()
	// 主节点侧：资源反代网关（会话登录）
	nodegatewayhandler.New(nodegatewaysvc.New(hosts)).Register(authed.Group(`/node`))
	// 子节点侧：本机接入配置（会话登录）
	nodeagenthandler.New(agents).RegisterSelf(authed.Group(`/nodeagent`))
	// 子节点侧：agent 协议 + 资源域白名单（节点令牌鉴权，不经 EntranceGuard）
	agentAPI := e.Group(nodeagentdata.APIPrefix, middleware.NodeTokenAuth(agents.VerifyReason))
	nodeagenthandler.New(agents).RegisterAgent(agentAPI)
	registerAgentResources(agentAPI)
	// 节点自助注册（主节点侧受理）：令牌同样走 X-Node-Token，但不经过
	// NodeTokenAuth——此刻节点还没被注册，没有任何既有令牌可比对，
	// 校验由 RegisterNode 内部对 node_join 逐枚完成。
	hostnodehandler.New(hosts).RegisterJoin(e.Group(nodeagentdata.APIPrefix))
}

// registerAgentResources 把资源域路由挂到 agent 链上。
//
// 白名单原则：**作用对象是「这台机器上的资源」**的域才开放。
// 用户 / 升级 / 设置 / 备份 / 安全入口 / 通知 / 商店 / 堡垒机 / 节点自身管理
// 属于「面板自身域」，一旦开放则一枚节点令牌等价于该机器的完全控制权，因此不挂。
//
// 副作用边界：这些 handler 的构造函数都是无状态轻对象（服务实例或无参构造），
// 这里**只注册路由**——不调用任何 Start* 方法，周期任务仍由 routes.go 单点启动，
// 否则会在子节点上跑出两份后台循环。
func registerAgentResources(g *gin.RouterGroup) {
	proxyhandler.New(proxysvc.New()).Register(g.Group(`/proxy`))
	upstreamhandler.New(upsvc.New()).Register(g.Group(`/upstream`))
	certificatehandler.New(sslsvc.NewService()).Register(g.Group(`/certificate`))
	dnsaccounthandler.New(dnsaccountsvc.NewService()).Register(g.Group(`/dnsaccount`))
	dnslinkhandler.New(dnsaccountsvc.NewService()).Register(g.Group(`/manager/dns`))
	dockerhandler.New(dockersvc.Svc).Register(g.Group(`/manager/docker`))
	// 容器 WebSocket 终端 / 日志流：REST 票据端点已随 Register 挂上，
	// 这里补齐 WS 端点本身，供主节点 WS 反代后凭目标节点票据连接
	dockerhandler.New(dockersvc.Svc).RegisterAgentWS(g.Group(`/manager/docker`))
	filehandler.New(filesvc.Svc).Register(g.Group(`/manager/file`))
	serviceshandler.New().Register(g.Group(`/manager/services`))
	databasehandler.New(dbsvc.Svc).Register(g.Group(`/manager/database`))
	firewallhandler.New(firewallsvc.FirewallSvc).Register(g.Group(`/firewall`))
	porthandler.New(portsvc.PortSvc).Register(g.Group(`/port`))
	cronhandler.New().Register(g.Group(`/cron`))
	routehandler.New(routesvc.Svc).Register(g.Group(`/route`))
	// 系统运行信息（环境 / 实时指标 / 概览 / 监听端口）+ 实时指标 WebSocket：
	// 只读端点 + 票据签发 + WS 推流一起挂上，仪表盘切到本节点后即可实时取数；
	// 链级鉴权由 NodeTokenAuth 承担，WS 票据仍由节点本机签发与核销
	sysinfohandler.New(sysinfosvc.SysInfoSvc).RegisterAgent(g.Group(`/system`))
}
