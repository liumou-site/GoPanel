// terminal_ws.go 数据库终端 WebSocket 泵接（核销票据 → 建会话 → Upgrade → 双向搬运）。
//
// 协议与容器终端一致：二进制帧为终端数据，文本帧为 {type:"resize"} 控制消息；
// 浏览器侧统一用 ws 传输字符串（term.onData 输出的就是字符串），服务端两种都收。
package database

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

const (
	// wsWriteWait 单次写超时
	wsWriteWait = 10 * time.Second
	// wsPongWait 读超时（收到 pong 续期）
	wsPongWait = 60 * time.Second
	// wsPingPeriod ping 周期（须小于 pongWait）
	wsPingPeriod = 54 * time.Second
	// wsMaxMessage 入站消息上限（键盘输入足够）
	wsMaxMessage = 32 * 1024
)

var terminalUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true }, //nolint:gosec // #nosec G114 -- 票据一次性且 60s 过期
}

// terminalResize 前端文本帧窗口尺寸消息。
type terminalResize struct {
	Type string `json:"type"` // 消息类型（固定 resize）
	Cols int    `json:"cols"` // 终端列数
	Rows int    `json:"rows"` // 终端行数
}

// ServeTerminal 处理数据库终端请求：核销票据 → 建会话 → 升级 WS → 泵接。
// 升级前的失败以 error 返回（由调用方写 JSON 响应）；升级成功后接管连接并返回 nil。
func ServeTerminal(w http.ResponseWriter, r *http.Request) error {
	params, err := ConsumeTerminalTicket(r.URL.Query().Get(`ticket`))
	if err != nil {
		return err
	}
	size := terminalSizeFromQuery(r)
	session, err := OpenTerminalSession(params, size)
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()

	ws, err := terminalUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	defer func() { _ = ws.Close() }()

	logger.Info(`数据库终端会话建立`,
		zap.String(`instance`, params.Uuid), zap.String(`name`, params.Name),
		zap.String(`from`, params.From), zap.String(`container`, params.Container),
		zap.String(`cli`, params.CliPath))

	done := pumpTerminalWS(ws, session)
	go keepTerminalAlive(ws)
	select {
	case <-done:
	case <-r.Context().Done():
	}
	return nil
}

// terminalSizeFromQuery 解析初始终端尺寸（缺省 80x24，越界回落默认值）。
func terminalSizeFromQuery(r *http.Request) terminalSize {
	size := terminalSize{Rows: 24, Cols: 80}
	if v, err := strconv.Atoi(r.URL.Query().Get(`rows`)); err == nil && v >= 2 && v <= 500 {
		size.Rows = uint(v)
	}
	if v, err := strconv.Atoi(r.URL.Query().Get(`cols`)); err == nil && v >= 2 && v <= 500 {
		size.Cols = uint(v)
	}
	return size
}

// pumpTerminalWS 启动双向搬运，任一方向断开即返回。
func pumpTerminalWS(ws *websocket.Conn, session *terminalSession) chan struct{} {
	done := make(chan struct{}, 2)
	go func() { // 会话 → 浏览器
		buf := make([]byte, 8192)
		for {
			n, rerr := session.Read(buf)
			if n > 0 {
				_ = ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
				if werr := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
					break
				}
			}
			if rerr != nil {
				break
			}
		}
		done <- struct{}{}
	}()
	go func() { // 浏览器 → 会话
		ws.SetReadLimit(wsMaxMessage)
		_ = ws.SetReadDeadline(time.Now().Add(wsPongWait))
		ws.SetPongHandler(func(string) error {
			return ws.SetReadDeadline(time.Now().Add(wsPongWait))
		})
		for {
			msgType, data, rerr := ws.ReadMessage()
			if rerr != nil {
				break
			}
			if msgType == websocket.TextMessage && applyResize(session, data) {
				continue
			}
			if _, werr := session.Write(data); werr != nil {
				break
			}
		}
		done <- struct{}{}
	}()
	return done
}

// applyResize 尝试把文本帧当 resize 控制消息处理（是控制消息返回 true）。
func applyResize(session *terminalSession, data []byte) bool {
	var rm terminalResize
	if json.Unmarshal(data, &rm) != nil || rm.Type != `resize` {
		return false
	}
	if rm.Cols < 2 || rm.Cols > 500 || rm.Rows < 2 || rm.Rows > 500 {
		return false
	}
	if session.Resize != nil {
		_ = session.Resize(terminalSize{Rows: uint(rm.Rows), Cols: uint(rm.Cols)})
	}
	return true
}

// keepTerminalAlive 周期性发送 WS ping 保活。
func keepTerminalAlive(ws *websocket.Conn) {
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()
	for range ticker.C {
		_ = ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
		if err := ws.WriteMessage(websocket.PingMessage, nil); err != nil {
			return
		}
	}
}
