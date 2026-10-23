// Package nodegateway 主节点资源反代网关的 gin 路由处理。
//
// 路由形态：ANY /api/node/:id/*path —— :id 为受管节点 UUID，
// *path 是该节点上的资源接口路径（与面板本机资源接口同形）。
// 代理细节全在 service/nodegateway，这里只做「解析节点 → 构造代理 → 输出错误」。
//
// 双通道：目标节点存在活跃反向隧道（子节点主动连接主节点）时，REST 走隧道
// 转发、WebSocket 经隧道桥接；无隧道则回退「主节点主动拨号」的直接反代
// （历史部署兼容，行为与之前完全一致）。
package nodegateway

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	"cnb.cool/liumou178/GoPanel/internal/response"
	nodegatewaysvc "cnb.cool/liumou178/GoPanel/internal/service/nodegateway"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
)

// Handler 资源反代网关注册器。
type Handler struct {
	svc     *nodegatewaysvc.Service // 反代服务（目标解析 + 代理构造）
	tunnels *nodetunnelsvc.Registry // 反向隧道注册表（nil 表示未启用隧道）
}

// New 创建反代网关处理器。
func New(svc *nodegatewaysvc.Service) *Handler {
	return &Handler{svc: svc}
}

// SetTunnels 注入反向隧道注册表（server 装配时调用）。
func (h *Handler) SetTunnels(t *nodetunnelsvc.Registry) { h.tunnels = t }

// Register 注册路由（需登录；节点令牌不通过这条链，见 server/routes_agent.go）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.Any(`/:id/*path`, h.Proxy)
}

// Proxy 把请求反代到目标节点的 agent 侧同名资源接口。
//
// 刻意不带 swagger 注解：本路由是 `Any` 通配（GET/POST/PUT/DELETE/PATCH 全部透传），
// 而 swag 只认固定 HTTP 方法，写成 `[any]` 会让 `swag init` 直接失败（invalid method），
// 写成单一方法又会把文档写成错的。资源接口的文档以节点侧同名接口为准。
//
// 通道顺序：**先查隧道，再解析登记地址**。隧道在建立时就完成了节点身份鉴权，
// 与「登记地址能否解析 / 能否拨通」无关——NAT 场景下地址往往是内网 IP 甚至
// 已失效，先解析地址会在隧道明明可用时把请求挡掉。
func (h *Handler) Proxy(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	agentPath := c.Param(`path`)
	if h.tunnels != nil {
		if conn := h.tunnels.Conn(uuid); conn != nil {
			h.proxyTunnel(c, conn, uuid, agentPath)
			return
		}
	}
	target, err := h.svc.Resolve(uuid)
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "节点不存在")
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "节点未签发接入令牌，请先重置令牌")
		default:
			_ = c.Error(err)
			response.ServerError(c, "节点信息解析失败")
		}
		return
	}
	onError := func(_ http.ResponseWriter, _ *http.Request, perr error) {
		// 反代失败统一按网关错误返回：调用方看到的是「节点不可达」，而不是本机 500。
		// 错误里必须带上目标节点与接入地址——只留一句「节点不可达」的话，
		// 「节点掉线」「地址配错」「节点侧资源接口报错」在日志里长得一模一样。
		_ = c.Error(fmt.Errorf(`反代到节点 %s（%s）失败: %w`, target.Uuid, target.Endpoint(), perr))
		response.Error(c, http.StatusBadGateway, "节点不可达："+perr.Error())
	}
	proxy := nodegatewaysvc.NewReverseProxy(target, agentPath, onError)
	proxy.ServeHTTP(c.Writer, c.Request)
	logWSUpgradeOutcome(c, target, agentPath)
}

// logWSUpgradeOutcome 直连反代的 WS 结果留痕：子节点对 Upgrade 返回非 101
// （票据失效 403 / 令牌失效 401 等）时，ReverseProxy 把子节点响应原样回给
// 浏览器，主节点侧看起来就像一次「正常完成」的请求，一行日志都没有。
// 排障时「主节点会话没过」与「子节点票据没过」必须分得清，这里补主节点视角；
// 错误进 gin 错误链，由 ErrorLog / AccessLog 统一带出。
func logWSUpgradeOutcome(c *gin.Context, target *nodegatewaysvc.Target, agentPath string) {
	if !websocket.IsWebSocketUpgrade(c.Request) {
		return
	}
	if st := c.Writer.Status(); st != http.StatusSwitchingProtocols {
		_ = c.Error(fmt.Errorf(`WS 反代到节点 %s（%s）%s 未升级：节点返回 %d`,
			target.Uuid, target.Endpoint(), agentPath, st))
	}
}

// proxyTunnel 经节点反向隧道转发：REST 走隧道传输，WebSocket 走隧道桥。
func (h *Handler) proxyTunnel(c *gin.Context, conn *nodetunnelsvc.Conn, uuid, agentPath string) {
	if websocket.IsWebSocketUpgrade(c.Request) {
		// 浏览器 Upgrade 经隧道桥到节点 agent WS（实时指标 / 容器终端等）
		conn.ServeUpgrade(c.Writer, c.Request, nodeagentdata.APIPrefix+nodegatewaysvc.AgentPath(agentPath))
		return
	}
	onError := func(_ http.ResponseWriter, _ *http.Request, perr error) {
		_ = c.Error(fmt.Errorf(`经隧道转发到节点 %s 失败: %w`, uuid, perr))
		response.Error(c, http.StatusBadGateway, "节点不可达："+perr.Error())
	}
	proxy := nodegatewaysvc.NewTunnelProxy(conn, agentPath, onError)
	proxy.ServeHTTP(c.Writer, c.Request)
}
