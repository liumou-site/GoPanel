// Package nodetunnel 节点反向隧道的主节点受理端点。
//
// 端点：GET /api/agent/tunnel（挂载在 agent 前缀下、不经 EntranceGuard 与登录
// 会话——子节点不可能持有主节点的安全入口，身份完全由本端点自行承担）。
//
// 双层鉴权（「令牌 + 来源 IP」互补）：
//   - X-Node-API-Key：按节点密钥反查记录并常数时间比对，失败统一 403（防枚举）；
//   - 来源 IP 白名单：严格模式（环境变量 GOPANEL_NODE_TUNNEL_STRICT_IP=1）下
//     来源 IP 必须等于该节点注册地址的主机 IP——「子节点的隧道只能从它登记的
//     出口接入」。非严格模式（默认）兼容 NAT：子节点出口 IP 与注册地址不一致
//     时仍可建立隧道，鉴权退化为仅凭令牌。
package nodetunnel

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
)

// EnvStrictIP 严格来源 IP 白名单开关的环境变量名。
//
// 开启后隧道连接来源 IP 必须与节点注册地址的主机一致；
// 默认关闭（子节点往往位于 NAT / 防火墙之后，出口 IP 与注册地址不同）。
const EnvStrictIP = `GOPANEL_NODE_TUNNEL_STRICT_IP`

// Handler 主节点隧道受理端点。
type Handler struct {
	hosts    *hostnodesvc.Service // 节点身份校验（TunnelIdentify）
	tunnels  *nodetunnelsvc.Registry
	strictIP bool
}

// New 创建隧道受理处理器。
func New(hosts *hostnodesvc.Service, tunnels *nodetunnelsvc.Registry) *Handler {
	strict := strings.Compare(strings.TrimSpace(os.Getenv(EnvStrictIP)), `1`) == 0
	return &Handler{hosts: hosts, tunnels: tunnels, strictIP: strict}
}

// Register 注册隧道受理端点（调用方必须保证挂载点不经登录会话）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(nd.TunnelPath, h.Tunnel)
}

// Tunnel 受理子节点的隧道连接：先鉴权（令牌 + 可选来源 IP），再升级为
// WebSocket，登记注册表并启动读循环。
//
// 升级成功后立即回发 hello 帧（协议版本上报）；随后连接进入纯隧道语义。
func (h *Handler) Tunnel(c *gin.Context) {
	apiKey := strings.TrimSpace(c.GetHeader(nodeagentdata.HeaderAPIKey))
	identity, err := h.hosts.TunnelIdentify(apiKey)
	if err != nil {
		logger.Warn(`拒绝节点隧道：凭据无效`,
			zap.String(`client`, c.ClientIP()),
			zap.String(`api_key_prefix`, apiKeyPrefix(apiKey)))
		c.Status(http.StatusForbidden)
		return
	}
	if h.strictIP && !ipOnAllowlist(identity.Address, c.ClientIP()) {
		logger.Warn(`拒绝节点隧道：来源 IP 不在节点 IP 白名单内`,
			zap.String(`node_uuid`, identity.Uuid),
			zap.String(`client`, c.ClientIP()),
			zap.String(`node_address`, identity.Address))
		c.Status(http.StatusForbidden)
		return
	}

	ws, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return // Upgrade 失败已由框架写响应
	}
	conn := nodetunnelsvc.NewConn(identity.Uuid, ws)
	if replaced := h.tunnels.Advertise(identity.Uuid, conn); replaced {
		logger.Info(`节点隧道被新连接替换`,
			zap.String(`node_uuid`, identity.Uuid))
	}
	go conn.ReadLoop()
	// 首帧 hello：向子节点回发本端协议版本（当前未做版本协商，仅留协议扩展位）
	_ = conn.Send(&nd.Message{Kind: nd.KindHello, Hello: &nd.Hello{Protocol: nd.ProtocolVersion}})
	logger.Info(`节点隧道建立`,
		zap.String(`node_uuid`, identity.Uuid),
		zap.String(`client`, c.ClientIP()))
}

// wsUpgrader 隧道升级器（端点已自行鉴权，CheckOrigin 恒放行——跨站脚本无法
// 携带节点 API Key，而携带 Key 的连接在握手阶段已被鉴权拦截）。
var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true },
}

// ipOnAllowlist 判断 client 是否命中节点注册地址的 IP 白名单。
// 仅识别 IP 字面量地址；注册地址为域名时按「不匹配」拒绝（严格模式下的诚实
// 行为——域名解析结果会随网络环境漂移，不适合作为白名单依据）。
func ipOnAllowlist(address, client string) bool {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return false
	}
	registered := net.ParseIP(parsed.Hostname())
	if registered == nil {
		return false
	}
	remote := net.ParseIP(strings.TrimSpace(client))
	if remote == nil {
		return false
	}
	return registered.Equal(remote)
}

// apiKeyPrefix 日志用的脱敏前缀（前 8 字符），避免在日志中留下完整凭据。
func apiKeyPrefix(key string) string {
	if len(key) <= 8 {
		return ``
	}
	return key[:8] + `…`
}
