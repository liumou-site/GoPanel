// Package nodegateway 主节点侧的资源反向代理。
//
// 背景：面板的资源接口（反向代理 / Docker / 端口 / 文件 / 服务 / 数据库 /
// 证书 / 上游 / 防火墙 / 定时任务 / 路由 / DNS）默认只作用于本机。多主机节点
// 落地后，「在对应资源页切换节点看该节点资源」由这条链路实现：
//
//	浏览器  GET /api/node/<uuid>/proxy/sites
//	  └─ 主节点网关（本包）改写为
//	浏览器  GET <节点地址>/api/agent/proxy/sites   + X-Node-Token
//
// 设计取舍与硬边界（明确不做静默降级）：
//   - 资源接口与节点侧 agent 路由**路径完全一致**，网关只替换主机与前缀，
//     因此前端无需为任何模块单独适配，新增资源域只要挂进白名单即可；
//   - HTTP 与 WebSocket 均反代：WS 的 Upgrade 由 httputil.ReverseProxy 透传到
//     节点 agent（实时指标 / 容器终端 / 容器日志流），票据仍由目标节点签发与核销；
//   - 只代理白名单资源域（见 server/routes_agent.go），用户 / 升级 / 设置 / 备份
//     等「面板自身域」不开放给节点，避免一个节点令牌等价于一台机器的完全控制权；
//   - 主节点会话凭据（Authorization / Cookie / EntranceCode）一律剥离，
//     不外泄到节点；节点离线不做本地兜底，直接把错误回给调用方。
package nodegateway

import (
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
)

// responseHeaderTimeout 等待节点响应头的超时；节点不可达时快速失败而不是挂死请求。
const responseHeaderTimeout = 30 * time.Second

// errInvalidAddress 节点接入地址非法或令牌缺失（数据被手工改坏 / 未签发令牌）。
var errInvalidAddress = errors.New(`节点接入地址非法或令牌缺失`)

// transport 反代用的连接池（与面板自身出站请求隔离，便于单独调参）。
var transport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	MaxIdleConns:          32,
	MaxIdleConnsPerHost:   8,
	IdleConnTimeout:       90 * time.Second,
	ResponseHeaderTimeout: responseHeaderTimeout,
	ExpectContinueTimeout: time.Second,
}

// Service 资源反代服务。
type Service struct {
	nodes *hostnodesvc.Service // 主节点侧节点服务（取地址 + 解密令牌）
}

// New 创建资源反代服务。
func New(nodes *hostnodesvc.Service) *Service {
	return &Service{nodes: nodes}
}

// Target 一次反代的目标节点。
type Target struct {
	Uuid   string // 目标节点 UUID（错误上下文里要能认出打的是哪台）
	Scheme string // http / https
	Host   string // host:port
	ApiKey string // 节点专属 API Key 明文（内嵌节点 UUID）
}

// Endpoint 目标节点的接入地址（形如 http://10.0.0.2:12395）。
func (t *Target) Endpoint() string { return t.Scheme + `://` + t.Host }

// Resolve 解析目标节点（地址解析 + 令牌解密）。
func (s *Service) Resolve(uuid string) (*Target, error) {
	access, err := s.nodes.Access(uuid)
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(strings.TrimSpace(access.Address))
	if err != nil || parsed.Host == `` {
		return nil, errInvalidAddress
	}
	return &Target{Uuid: uuid, Scheme: parsed.Scheme, Host: parsed.Host, ApiKey: access.ApiKey}, nil
}

// NewReverseProxy 构造到目标节点的反向代理。
//
// agentPath 为目标节点 agent 侧路径（形如 /proxy/sites，即入站路径去掉 /node/<uuid> 前缀）；
// onError 由 handler 注入，用于输出面板统一错误信封。
func NewReverseProxy(target *Target, agentPath string, onError func(http.ResponseWriter, *http.Request, error)) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			out := pr.Out
			out.URL.Scheme = target.Scheme
			out.URL.Host = target.Host
			out.URL.Path = nodeagentdata.APIPrefix + AgentPath(agentPath)
			out.URL.RawPath = ``
			out.Host = target.Host
			// 主节点凭据不外泄到节点：节点侧只认该节点专属的 X-Node-API-Key
			out.Header.Del(`Authorization`)
			out.Header.Del(`Cookie`)
			out.Header.Del(`EntranceCode`)
			pr.SetXForwarded()
			out.Header.Set(nodeagentdata.HeaderAPIKey, target.ApiKey)
		},
		ErrorHandler: onError,
	}
}

// NewTunnelProxy 构造经「节点反向隧道」转发的反向代理。
//
// 与 NewReverseProxy 的差别：不设目标地址——隧道在建立时已锁定节点身份，
// 传输层（nodetunnel.Transport）只关心方法/路径/头/体，URL 的 scheme/host
// 仅是占位；入站凭据仍由传输层剔除（见 nodetunnel.flatHeaders），因此这里
// 无需再显式剥离。
func NewTunnelProxy(conn *nodetunnelsvc.Conn, agentPath string, onError func(http.ResponseWriter, *http.Request, error)) *httputil.ReverseProxy {
	tr := nodetunnelsvc.NewTransport(conn)
	tr.Timeout = responseHeaderTimeout
	return &httputil.ReverseProxy{
		Transport: tr,
		Rewrite: func(pr *httputil.ProxyRequest) {
			out := pr.Out
			out.URL.Scheme = `http`
			out.URL.Host = `node-tunnel`
			out.URL.Path = nodeagentdata.APIPrefix + AgentPath(agentPath)
			out.URL.RawPath = ``
			pr.SetXForwarded()
		},
		ErrorHandler: onError,
	}
}

// AgentPath 归一化 agent 侧路径：空路径回退为根，且保证以 `/` 开头。
func AgentPath(path string) string {
	path = strings.TrimSpace(path)
	if path == `` {
		return `/`
	}
	if !strings.HasPrefix(path, `/`) {
		return `/` + path
	}
	return path
}
