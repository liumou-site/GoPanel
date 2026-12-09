// terminal_ws_control.go 数据库终端的 WS 控制帧协议与并发安全写入器。
//
// 协议约定：二进制帧=终端数据；文本帧=JSON 控制消息（resize / 服务端下发的
// session、closed）。带未知 type 的 JSON 一律丢弃，绝不写进 PTY——避免用户
// 粘贴 JSON 之外，也堵住「构造文本帧注入控制指令」的面。旧标签页发来的纯
// 文本输入（非 JSON）仍按终端数据兼容处理。
package database

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// WS 关闭码（4000+ 应用自定义段，与 1Panel 4404/4409 同义）。
const (
	wsCloseSessionGone = 4404 // 会话已结束或不存在
	wsCloseTakenOver   = 4409 // 会话被其它连接接管
)

// 控制帧类型。
const (
	ctlResize  = `resize`  // 前端 → 服务端：调整窗口
	ctlSession = `session` // 服务端 → 前端：首帧下发会话号
	ctlClosed  = `closed`  // 服务端 → 前端：会话结束原因
)

// terminalControlFrame 文本控制帧（前后端共用的最小协议）。
type terminalControlFrame struct {
	Type      string `json:"type"`
	Cols      int    `json:"cols,omitempty"`
	Rows      int    `json:"rows,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Message   string `json:"message,omitempty"`
}

// terminalFrameKind 文本帧分类结果。
type terminalFrameKind int

const (
	terminalFrameInput          terminalFrameKind = iota // 普通终端输入
	terminalFrameControl                                 // 已知控制帧
	terminalFrameUnknownControl                          // 带未知 type 的 JSON，丢弃
)

// classifyTerminalFrame 判定一帧的用途。二进制帧恒为终端输入。
func classifyTerminalFrame(msgType int, data []byte) (terminalControlFrame, terminalFrameKind) {
	if msgType == websocket.BinaryMessage {
		return terminalControlFrame{}, terminalFrameInput
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return terminalControlFrame{}, terminalFrameInput
	}
	var f terminalControlFrame
	if json.Unmarshal(trimmed, &f) != nil {
		return terminalControlFrame{}, terminalFrameInput
	}
	if strings.Compare(f.Type, ``) == 0 {
		return terminalControlFrame{}, terminalFrameInput // 普通 JSON 文本，交给 CLI
	}
	switch f.Type {
	case ctlResize, ctlSession, ctlClosed:
		return f, terminalFrameControl
	default:
		return f, terminalFrameUnknownControl
	}
}

// validResize 控制帧的尺寸是否合法。
func (f terminalControlFrame) validResize() bool {
	return strings.Compare(f.Type, ctlResize) == 0 && f.Cols >= 2 && f.Cols <= 500 && f.Rows >= 2 && f.Rows <= 500
}

// terminalWSWriter 串行化所有 WS 写操作（gorilla 不允许并发写）。
// pump 的 writer 与 ping 保活共用一个锁，避免帧交错导致连接被强制关闭。
type terminalWSWriter struct {
	mu sync.Mutex
	ws *websocket.Conn
}

func (w *terminalWSWriter) write(msgType int, data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
	return w.ws.WriteMessage(msgType, data)
}

// Binary 发送终端输出。
func (w *terminalWSWriter) Binary(data []byte) error {
	return w.write(websocket.BinaryMessage, data)
}

// Control 发送 JSON 控制帧。
func (w *terminalWSWriter) Control(f terminalControlFrame) error {
	body, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return w.write(websocket.TextMessage, body)
}

// Ping 心跳。
func (w *terminalWSWriter) Ping() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
	return w.ws.WriteMessage(websocket.PingMessage, nil)
}

// CloseWithCode 发送应用关闭码并关闭连接。
func (w *terminalWSWriter) CloseWithCode(code int, text string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
	_ = w.ws.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(code, text), time.Now().Add(wsWriteWait))
	_ = w.ws.Close()
}
