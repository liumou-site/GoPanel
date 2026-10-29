// ws_writer.go WebSocket 写操作串行化。
//
// gorilla/websocket 不允许并发调用写方法，而终端与旁观通道都存在
// 「输出转发」与「保活 ping」两个写来源，因此统一经由本类型加锁写入。
package bastion

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// wsWriter 串行化单个 WebSocket 连接的写操作。
type wsWriter struct {
	mu sync.Mutex      // 写锁，串行化并发写
	ws *websocket.Conn // 底层 WebSocket 连接
}

// newWSWriter 包装一个已升级的 WebSocket 连接。
func newWSWriter(ws *websocket.Conn) *wsWriter { return &wsWriter{ws: ws} }

// writeBinary 写入一帧二进制数据（终端输出）。
func (w *wsWriter) writeBinary(b []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
	return w.ws.WriteMessage(websocket.BinaryMessage, b)
}

// writeText 写入一帧文本数据（控制消息：resize 回执 / 水印配置）。
func (w *wsWriter) writeText(b []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
	return w.ws.WriteMessage(websocket.TextMessage, b)
}

// writePing 写入保活帧。
func (w *wsWriter) writePing() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
	return w.ws.WriteMessage(websocket.PingMessage, nil)
}
