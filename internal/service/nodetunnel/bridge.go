// bridge.go WebSocket 桥：把一条「本地 WS」（主节点侧=浏览器升级面，子节点侧
// =本机 agent WS）与隧道帧（ws_open / ws_data / ws_close）双向接通。
//
// 语义等价于「主节点把 Upgrade 直接透传到子节点」：浏览器侧的任意消息类型
// （text/binary/close）由 pumpLocal 读入并装进 ws_data 帧，经隧道到达对端后
// 由 tunnelData 原样写回本地 WS，对端同理反向。控制帧（ping/pong）不跨隧道
// 转发——两端各自的 WS 栈负责保活。
package nodetunnel

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

// WireBridge 一条 WS 桥：local 为本地端点连接，tunnel 为隧道连接。
type WireBridge struct {
	conn  *Conn
	sid   string
	local *websocket.Conn

	writeMu  sync.Mutex
	done     chan struct{}
	doneOnce sync.Once
}

// newWireBridge 创建并登记一条桥（调用方随后负责启动 pumpLocal）。
func newWireBridge(conn *Conn, sid string, local *websocket.Conn) *WireBridge {
	return &WireBridge{conn: conn, sid: sid, local: local, done: make(chan struct{})}
}

// pumpLocal 读本地 WS → 经隧道转发（Text/Binary 帧原样搬运，控制帧跳过，
// 读到错误或 Close 帧则发 ws_close 收敛）。
func (b *WireBridge) pumpLocal() {
	defer b.finish()
	for {
		mt, data, err := b.local.ReadMessage()
		if err != nil {
			logLocalReadEnd(b.sid, err)
			_ = b.conn.Send(&nd.Message{Kind: nd.KindWSClose, Sid: b.sid})
			return
		}
		switch mt {
		case websocket.CloseMessage:
			_ = b.conn.Send(&nd.Message{Kind: nd.KindWSClose, Sid: b.sid})
			return
		case websocket.PingMessage, websocket.PongMessage:
			continue // 控制帧各自本端处理，不占隧道带宽
		default:
			if err := b.conn.Send(&nd.Message{Kind: nd.KindWSData, Sid: b.sid, Op: mt, Data: data}); err != nil {
				// 隧道写失败即连接级故障，ReadLoop 会整体收敛，这里只留痕
				logger.Debug(`节点隧道 WS 桥隧道侧写失败`,
					zap.String(`sid`, b.sid), zap.Error(err))
				return
			}
		}
	}
}

// tunnelData 隧道 → 本地 WS（由隧道读循环分派调用）。
func (b *WireBridge) tunnelData(op int, payload []byte) {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	if op == websocket.CloseMessage {
		b.sendCloseLocked()
		b.finish()
		return
	}
	_ = b.local.SetWriteDeadline(time.Now().Add(writeWait))
	if err := b.local.WriteMessage(op, payload); err != nil {
		// 浏览器侧已断开属常规收尾；日志降为 Debug，避免正常开关页面刷屏
		logger.Debug(`节点隧道 WS 桥本地端写失败`,
			zap.String(`sid`, b.sid), zap.Error(err))
		b.finish()
	}
}

// shutdownFromTunnel 隧道侧要求收敛（对端关闭 / 连接整体关闭），幂等。
func (b *WireBridge) shutdownFromTunnel() error {
	b.writeMu.Lock()
	b.sendCloseLocked()
	b.writeMu.Unlock()
	b.finish()
	return nil
}

// sendCloseLocked 向本地 WS 写一条正常关闭帧（调用方必须持有 writeMu）。
func (b *WireBridge) sendCloseLocked() {
	_ = b.local.SetWriteDeadline(time.Now().Add(writeWait))
	_ = b.local.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ``),
		time.Now().Add(writeWait),
	)
}

// terminate 强制结束桥（不写关闭帧）：隧道连接整体已断 / 或需要立刻收敛时，
// 优雅帧没有意义还可能阻塞在对方不读的写锁上，直接关闭本地连接让对端读错误
// 立刻恢复。幂等，可与 finish 并发安全（各自的收尾由 doneOnce 保护）。
func (b *WireBridge) terminate() {
	b.doneOnce.Do(func() {
		close(b.done)
		_ = b.local.Close()
		b.conn.removeBridge(b.sid)
	})
}

// finish 幂等收尾：关闭本地连接并从隧道连接注销桥。
func (b *WireBridge) finish() {
	b.doneOnce.Do(func() {
		close(b.done)
		_ = b.local.Close()
		b.conn.removeBridge(b.sid)
	})
}

// logLocalReadEnd 本地 WS 读结束留痕：正常关闭（用户关页 / 主动断开）只留
// Debug，异常断开（协议错误 / 超时 / 网络中断）升 Warn——排障时要能区分
// 「用户正常关了」与「连接断了」。
func logLocalReadEnd(sid string, err error) {
	if websocket.IsCloseError(err,
		websocket.CloseNormalClosure, websocket.CloseGoingAway, websocket.CloseNoStatusReceived) {
		logger.Debug(`节点隧道 WS 桥本地端正常关闭`, zap.String(`sid`, sid))
		return
	}
	logger.Warn(`节点隧道 WS 桥本地端读异常`, zap.String(`sid`, sid), zap.Error(err))
}
