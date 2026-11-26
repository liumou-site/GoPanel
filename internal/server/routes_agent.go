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

	"cnb.cool/liumou178/GoPanel/internal/config"
	certificatehandler "cnb.cool/liumou178/GoPanel/internal/handler/certificate"
	configsynchandler "cnb.cool/liumou178/GoPanel/internal/handler/configsync"
	containerhandler "cnb.cool/liumou178/GoPanel/internal/handler/container"
	cronhandler "cnb.cool/liumou178/GoPanel/internal/handler/cron"
	dashboardhandler "cnb.cool/liumou178/GoPanel/internal/handler/dashboard"
	databasehandler "cnb.cool/liumou178/GoPanel/internal/handler/database"
	dnsaccounthandler "cnb.cool/liumou178/GoPanel/internal/handler/dnsaccount"
	dnslinkhandler "cnb.cool/liumou178/GoPanel/internal/handler/dnslink"
	filehandler "cnb.cool/liumou178/GoPanel/internal/handler/file"
	firewallhandler "cnb.cool/liumou178/GoPanel/internal/handler/firewall"
	hostnodehandler "cnb.cool/liumou178/GoPanel/internal/handler/hostnode"
	nodeagenthandler "cnb.cool/liumou178/GoPanel/internal/handler/nodeagent"
	nodegatewayhandler "cnb.cool/liumou178/GoPanel/internal/handler/nodegateway"
	nodetunnelhandler "cnb.cool/liumou178/GoPanel/internal/handler/nodetunnel"
	porthandler "cnb.cool/liumou178/GoPanel/internal/handler/port"
	proxyhandler "cnb.cool/liumou178/GoPanel/internal/handler/proxy"
	routehandler "cnb.cool/liumou178/GoPanel/internal/handler/route"
	serviceshandler "cnb.cool/liumou178/GoPanel/internal/handler/services"
	sshhandler "cnb.cool/liumou178/GoPanel/internal/handler/ssh"
	storehandler "cnb.cool/liumou178/GoPanel/internal/handler/store"
	sysinfohandler "cnb.cool/liumou178/GoPanel/internal/handler/sysinfo"
	systemcheckhandler "cnb.cool/liumou178/GoPanel/internal/handler/systemcheck"
	taskhandler "cnb.cool/liumou178/GoPanel/internal/handler/task"
	upstreamhandler "cnb.cool/liumou178/GoPanel/internal/handler/upstream"
	wafhandler "cnb.cool/liumou178/GoPanel/internal/handler/waf"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	dashboardsvc "cnb.cool/liumou178/GoPanel/internal/service/dashboard"
	dbsvc "cnb.cool/liumou178/GoPanel/internal/service/database"
	dnsaccountsvc "cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	filesvc "cnb.cool/liumou178/GoPanel/internal/service/file"
	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	nodeagentsvc "cnb.cool/liumou178/GoPanel/internal/service/nodeagent"
	nodegatewaysvc "cnb.cool/liumou178/GoPanel/internal/service/nodegateway"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
	portsvc "cnb.cool/liumou178/GoPanel/internal/service/port"
	proxysvc "cnb.cool/liumou178/GoPanel/internal/service/proxy"
	routesvc "cnb.cool/liumou178/GoPanel/internal/service/route"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	configsyncsvc "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"
	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"
	wafsvc "cnb.cool/liumou178/GoPanel/internal/service/waf"
)

// registerAgentAndNodeGateway 装配多主机节点链路。
//
// hosts 为主节点侧共享的节点服务实例（与 hostnode 业务域、周期监控共用同一份，
// 避免 monitor 与手动探测落在两份实例上）。
func registerAgentAndNodeGateway(e *gin.Engine, authed *gin.RouterGroup, hosts *hostnodesvc.Service, cfg *config.Config) {
	agents := nodeagentsvc.New()
	// 「最多两级节点」：本机已作为子节点接入上级面板时，不再受理其他节点的
	// 加入申请（审批同样拒绝）。判定注入到 hostnode 服务，避免两个方向的服务
	// 互相引用；每次启动装配一次，运行期读的是本机实时接入状态。
	hostnodesvc.SetChildNodeChecker(agents.Joined)
	// 节点反向隧道注册表：子节点主动连回主节点的长连接（适配主节点无法主动
	// 连接子节点的 NAT/防火墙场景）。网关、探测、采样、推送直连优先，
	// 直连失败时经隧道兜底；隧道端点与子节点隧道客户端（StartTunnel）也在此装配。
	tunnels := nodetunnelsvc.NewRegistry()
	hosts.SetTunnels(tunnels)
	// 主节点侧：资源反代网关（会话登录；直连优先，失败经隧道兜底）
	gateway := nodegatewayhandler.New(nodegatewaysvc.New(hosts))
	gateway.SetTunnels(tunnels)
	gateway.Register(authed.Group(`/node`))
	// 主节点侧：受理子节点隧道连接（令牌 + 可选来源 IP 白名单，不经会话）
	nodetunnelhandler.New(hosts, tunnels).Register(e.Group(nodeagentdata.APIPrefix))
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
	// 子节点侧：出站反向隧道客户端（拨号 + 断线退避重试 + 进程内执行 agent
	// 请求 / WS 桥）与审批结果后台轮询（无人值守自动领取 API Key——纳管闭环
	// 的最后一环，缺了它「主节点已同意」的子节点永远拿不到令牌、显示离线）。
	// 无论本机角色都启动：未接入任一主节点时静默扫描。
	agents.SetLocalEngine(e)
	agents.SetLocalPort(cfg.Server.Port)
	agents.StartTunnel()
	agents.StartApplyWatcher()
}

// registerAgentResources 把资源域路由挂到 agent 链上。
//
// 白名单原则：**作用对象是「这台机器上的资源」**的域才开放。
// 用户 / 升级 / 设置 / 备份 / 安全入口 / 通知 / 堡垒机 / 节点自身管理
// 属于「面板自身域」，一旦开放则一枚节点令牌等价于该机器的完全控制权，因此不挂。
//
// SSH / 应用商店 / 任务中心按「主节点代管理」开放：数据来自节点上报，
// 写操作（改 sshd、装应用、终止任务）都落在节点上执行，主节点页面只做代管理，
// 不转存节点数据、也不替节点做决定。
//
// 副作用边界：这些 handler 的构造函数都是无状态轻对象（服务实例或无参构造），
// 这里**只注册路由**——不调用任何 Start* 方法，周期任务仍由 routes.go 单点启动，
// 否则会在子节点上跑出两份后台循环。
func registerAgentResources(g *gin.RouterGroup) {
	// 首页资源统计：只读计数（本机面板库里的代理/证书/Docker/数据库等数量），
	// 主节点切到该节点后首页跟着显示它的资源规模，避免「切了节点数字却没变」。
	dashboardhandler.New(dashboardsvc.New()).Register(g.Group(`/dashboard`))
	proxyhandler.New(proxysvc.New()).Register(g.Group(`/proxy`))
	upstreamhandler.New(upsvc.New()).Register(g.Group(`/upstream`))
	certificatehandler.New(sslsvc.NewService()).Register(g.Group(`/certificate`))
	dnsaccounthandler.New(dnsaccountsvc.NewService()).Register(g.Group(`/dnsaccount`))
	dnslinkhandler.New(dnsaccountsvc.NewService()).Register(g.Group(`/manager/dns`))
	containerhandler.New(containersvc.Svc).Register(g.Group(`/manager/container`))
	// 容器 WebSocket 终端 / 日志流：REST 票据端点已随 Register 挂上，
	// 这里补齐 WS 端点本身，供主节点 WS 反代后凭目标节点票据连接
	containerhandler.New(containersvc.Svc).RegisterAgentWS(g.Group(`/manager/container`))
	filehandler.New(filesvc.Svc).Register(g.Group(`/manager/file`))
	serviceshandler.New().Register(g.Group(`/manager/services`))
	databasehandler.New(dbsvc.Svc).Register(g.Group(`/manager/database`))
	// 数据库实例终端 WS：票据由节点本机签发并核销，主节点只把 Upgrade 透传过来
	databasehandler.New(dbsvc.Svc).RegisterTerminalWS(g.Group(`/manager/database`))
	firewallhandler.New(firewallsvc.FirewallSvc).Register(g.Group(`/firewall`))
	// WAF：引擎状态、全局设置、自定义规则、站点级配置与审计日志都来自这台机器的
	// nginx 配置与 data/waf 目录；主节点切到节点后看到的就是该节点自己的 WAF。
	wafhandler.New(wafsvc.New()).Register(g.Group(`/waf`))
	porthandler.New(portsvc.PortSvc).Register(g.Group(`/port`))
	cronhandler.New().Register(g.Group(`/cron`))
	routehandler.New(routesvc.Svc).Register(g.Group(`/route`))
	// SSH 管理：改 sshd 配置 / 密钥 / 白名单都在节点上执行
	sshH := sshhandler.New()
	sshH.Register(g.Group(`/ssh`))
	// 宿主机 Web 终端：票据由节点签发，主节点网关把 Upgrade 透传到节点
	sshH.RegisterPublic(g.Group(`/ssh`))
	// 应用商店：安装/卸载/启停都在节点上跑，节点自己的任务中心能看到这些任务
	storehandler.New(storesvc.StoreSvc).Register(g.Group(`/store`))
	// 任务中心：任务记录与日志都在节点侧，主节点只做展示与转发
	taskhandler.New(tasksvc.Svc).Register(g.Group(`/tasks`))
	// 配置文件在线编辑（nginx/openresty/caddy）：保存/重载都实时落在该节点上
	// （「修改即下发」，替代已移除的「改完再推送」二段式）；面板配置库同步
	// 端点（scan/import_local/export_local）不在此列，仍只在主节点本机链开放
	configsynchandler.New(configsyncsvc.ConfigSyncSvc).RegisterFiles(g.Group(`/config-sync`))
	// 系统运行信息（环境 / 实时指标 / 概览 / 监听端口）+ 实时指标 WebSocket：
	// 只读端点 + 票据签发 + WS 推流一起挂上，仪表盘切到本节点后即可实时取数；
	// 链级鉴权由 NodeTokenAuth 承担，WS 票据仍由节点本机签发与核销
	sysinfohandler.New(sysinfosvc.SysInfoSvc).RegisterAgent(g.Group(`/system`))
	// 宿主机体检：只读结论（含分值），主节点多节点总览据此横向比较各节点。
	// 不挂 check/nodes —— 那是主节点视角的聚合，子节点上再聚合会与
	// 「最多两级节点」的硬边界冲突。
	systemcheckhandler.New().RegisterAgent(g.Group(`/system`))
}
