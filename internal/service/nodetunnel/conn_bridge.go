// conn_bridge.go 隧道上的 WebSocket 桥：浏览器侧 Upgrade 会话与隧道帧之间
// 的双向搬运，以及帧载荷用到的公共小工具（WS 升级 / 头拍平 / 帧 ID）。
//
// 主节点：ServeUpgrade 把浏览器 WS 升级到本地连接，发 ws_open 帧让子节点拨号
// 本机 agent WS，桥的两端分别是「浏览器」与「子节点本机」；
// 子节点：BridgeFromChild 把已拨到本机 agent WS 的连接挂到桥上。
// 帧级的双向透传逻辑在 bridge.go（WireBridge），本文件只负责「挂桥 / 摘桥」
// 与升级、编解码相关的辅助。
package nodetunnel

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

// ServeUpgrade 主节点侧：把浏览器 WebSocket 升级为本地 WS，并与隧道建立
// 桥接（子节点侧由 WSOpenHandler 拨号本机 agent WS 完成桥的另一端）。
// agentPath 为子节点侧 agent WS 路径（形如 /api/agent/system/metrics_stream）。
func (c *Conn) ServeUpgrade(w http.ResponseWriter, r *http.Request, agentPath string) {
	browser, err := upgradeWS(w, r)
	if err != nil {
		// Upgrade 已自行写入 HTTP 错误响应；原因必须留痕，否则主节点侧只见
		// 一次「状态码异常的 GET」，无从知道是握手头问题还是升级器拒绝。
		logger.Warn(`节点隧道 WS 升级失败`,
			zap.String(`node_uuid`, c.Uuid), zap.String(`path`, agentPath), zap.Error(err))
		return
	}
	sid := newConnID()
	bridge := newWireBridge(c, sid, browser)
	c.addBridge(sid, bridge)
	if err := c.Send(&nd.Message{
		Kind: nd.KindWSOpen,
		Sid:  sid,
		Open: &nd.WSOpen{
			Method:  r.Method,
			Path:    agentPath,
			Query:   r.URL.RawQuery,
			Headers: flatHeaders(r.Header),
		},
	}); err != nil {
		c.removeBridge(sid)
		bridge.shutdownFromTunnel()
		// 浏览器侧 101 已发出，这条失败在 HTTP 访问日志里完全不可见：
		// 只能在这里留痕（典型原因：隧道已断但在途未感知）。
		logger.Warn(`节点隧道 WS 桥建立失败：ws_open 下发失败`,
			zap.String(`node_uuid`, c.Uuid), zap.String(`sid`, sid),
			zap.String(`path`, agentPath), zap.Error(err))
		return
	}
	go bridge.pumpLocal()
}

// BridgeFromChild 子节点侧：把一条已拨号到本机 agent WS 的连接挂到桥上，并
// 启动本地→隧道的泵。调用时机：WSOpenHandler 已成功拨号本机 WS。
func (c *Conn) BridgeFromChild(sid string, local *websocket.Conn) {
	b := newWireBridge(c, sid, local)
	c.addBridge(sid, b)
	go b.pumpLocal()
}

func (c *Conn) addBridge(sid string, b *WireBridge) {
	c.bridgesMu.Lock()
	defer c.bridgesMu.Unlock()
	if old, ok := c.bridges[sid]; ok {
		old.shutdownFromTunnel()
	}
	c.bridges[sid] = b
}

func (c *Conn) removeBridge(sid string) {
	c.bridgesMu.Lock()
	delete(c.bridges, sid)
	c.bridgesMu.Unlock()
}

func (c *Conn) bridge(sid string) *WireBridge {
	c.bridgesMu.Lock()
	defer c.bridgesMu.Unlock()
	return c.bridges[sid]
}

// upgradeWS 浏览器侧 WS 升级（主节点网关用）。
//
// CheckOrigin 恒放行：/node/<uuid>/... 这条链已被主节点会话（AuthRequired）
// 把守，浏览器同源/跨源都不构成新的攻击面；子节点侧仍以本机票据二次校验。
var upgradeWS = func(w http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	up := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin:     func(*http.Request) bool { return true },
	}
	return up.Upgrade(w, r, nil)
}

// flatHeaders 把 http.Header 拍平成单值 map（多值头保留首个，与常见反代一致）。
// 会话层凭据（Authorization / Cookie / EntranceCode / X-Node-API-Key）一律不
// 进入隧道：隧道身份在建立时已锁定，重复透传这些头只会增加泄漏面；子节点侧
// 执行时按需自行注入本机 Key（见 nodeagent.tunnelRequest）。
func flatHeaders(h http.Header) map[string]string {
	out := map[string]string{}
	for k, vals := range h {
		if len(vals) == 0 || strings.Compare(vals[0], ``) == 0 {
			continue
		}
		switch k {
		case `Authorization`, `Cookie`, `EntranceCode`, `X-Node-API-Key`:
			continue
		}
		out[k] = vals[0]
	}
	return out
}

// newConnID 生成连接内唯一 ID（16 字节随机 hex，碰撞概率可忽略）。
func newConnID() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
