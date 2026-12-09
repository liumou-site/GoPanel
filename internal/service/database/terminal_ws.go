// terminal_ws.go 数据库终端 WebSocket 泵接：票据核销 → 新建/附着会话 → 双向搬运。
//
// 与 1Panel 的 Session/attachment 同款：PTY 归长驻会话所有，WS 只是可反复
// 附着的订阅者。断线只 detach（PTY 与输出缓冲保留），重连凭新签票据附着并
// 先回放缓冲；会话失效时自动回退为全新会话，首帧 session 控制消息带新 ID。
//
// 协议：二进制帧=终端数据，文本帧=JSON 控制消息（resize / 服务端 session、closed）。
package database

import (
	"net/http"
	"strconv"
	"strings"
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

// ServeTerminal 处理数据库终端请求：核销票据 → 新建/附着会话 → Upgrade → 泵接。
// 升级前的失败以 error 返回（由调用方写 JSON 响应）；升级成功后接管连接并返回 nil。
func ServeTerminal(w http.ResponseWriter, r *http.Request) error {
	params, sessionID, err := ConsumeTerminalTicketFull(r.URL.Query().Get(`ticket`))
	if err != nil {
		return err
	}
	size := terminalSizeFromQuery(r)
	res, err := resolveTerminalSession(params, sessionID, size)
	if err != nil {
		return err
	}

	ws, err := terminalUpgrader.Upgrade(w, r, nil)
	if err != nil {
		// 升级失败：新建的会话直接销毁，附着的既有会话仅脱离（留给其它连接重连）
		if res.created {
			res.live.Close(`upgrade_failed`)
		} else {
			res.live.DetachIf(res.out)
		}
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	defer func() { _ = ws.Close() }()

	writer := &terminalWSWriter{ws: ws}
	// 首帧下发会话号：会话失效回退为新会话时，前端据此更新重连目标
	_ = writer.Control(terminalControlFrame{Type: ctlSession, SessionID: res.live.ID})
	if len(res.replay) > 0 {
		_ = writer.Binary(res.replay)
	}
	logger.Info(`数据库终端连接附着`,
		zap.String(`session_id`, res.live.ID), zap.String(`instance`, res.live.InstanceUuid),
		zap.String(`from`, res.live.From), zap.Int(`replay_bytes`, len(res.replay)))

	done := make(chan struct{}, 2)
	stop := make(chan struct{})
	pumpTerminalWS(terminalPumpParams{
		ws: ws, writer: writer, live: res.live, out: res.out, done: done, stop: stop,
	})
	go keepTerminalAlive(writer, stop)
	select {
	case <-done:
	case <-r.Context().Done():
	}
	close(stop)
	res.live.DetachIf(res.out)
	return nil
}

// terminalAttachResult 一次附着的结果（created 供升级失败时决定是否销毁 PTY）。
type terminalAttachResult struct {
	live    *terminalLive
	replay  []byte
	out     chan []byte
	created bool
}

// resolveTerminalSession 按票据里的会话号附着；会话不存在/已结束/跨实例时
// 自动新建一个（前端会从首帧拿到新 ID），保证重连永远有可用终端。
func resolveTerminalSession(params *terminalParams, sessionID string, size terminalSize) (*terminalAttachResult, error) {
	if strings.Compare(sessionID, ``) != 0 {
		if live, ok := terminalSessions.Get(sessionID); ok &&
			live != nil && strings.Compare(live.InstanceUuid, params.Uuid) == 0 && !live.IsClosed() {
			replay, out := live.Attach()
			_ = live.Resize(size)
			return &terminalAttachResult{live: live, replay: replay, out: out}, nil
		}
	}
	stream, err := OpenTerminalSession(params, size)
	if err != nil {
		return nil, err
	}
	live := newTerminalLive(params, stream)
	replay, out := live.Attach()
	return &terminalAttachResult{live: live, replay: replay, out: out, created: true}, nil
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

// terminalPumpParams 泵接参数（聚合以满足单函数 ≤4 参数规范）。
type terminalPumpParams struct {
	ws     *websocket.Conn
	writer *terminalWSWriter
	live   *terminalLive
	out    chan []byte
	done   chan<- struct{}
	stop   <-chan struct{}
}

// pumpTerminalWS 启动双向搬运，任一方向断开即通知 done。
func pumpTerminalWS(p terminalPumpParams) {
	ws, writer, live := p.ws, p.writer, p.live
	out, done, stop := p.out, p.done, p.stop
	// 会话 → 浏览器：只从当前附着通道消费，通道被顶替即说明被接管
	go func() {
		defer func() { done <- struct{}{} }()
		for {
			select {
			case chunk, ok := <-out:
				if !ok {
					select {
					case <-live.Closed():
						writer.CloseWithCode(wsCloseSessionGone, closeReason(live))
					default:
						writer.CloseWithCode(wsCloseTakenOver, `session taken over`)
					}
					return
				}
				if writer.Binary(chunk) != nil {
					return
				}
				live.Touch()
			case <-live.Closed():
				reason := closeReason(live)
				_ = writer.Control(terminalControlFrame{Type: ctlClosed, Message: reason})
				writer.CloseWithCode(wsCloseSessionGone, reason)
				return
			case <-stop:
				return
			}
		}
	}()
	// 浏览器 → 会话：二进制与普通文本写入 PTY，控制帧单独分派
	go func() {
		defer func() { done <- struct{}{} }()
		ws.SetReadLimit(wsMaxMessage)
		_ = ws.SetReadDeadline(time.Now().Add(wsPongWait))
		ws.SetPongHandler(func(string) error {
			return ws.SetReadDeadline(time.Now().Add(wsPongWait))
		})
		for {
			msgType, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			frame, kind := classifyTerminalFrame(msgType, data)
			switch kind {
			case terminalFrameUnknownControl:
				continue // 未知控制帧丢弃，绝不写进 PTY
			case terminalFrameControl:
				if frame.validResize() {
					_ = live.Resize(terminalSize{Rows: uint(frame.Rows), Cols: uint(frame.Cols)})
				}
				continue
			default:
				if live.Write(data) != nil {
					return
				}
			}
		}
	}()
}

// closeReason 会话结束原因，写进 WS 关闭帧 reason 供前端区分
// 「管理员强制关闭」（不再自动重连）与「PTY 正常退出」（可重连新会话）。
func closeReason(live *terminalLive) string {
	if reason := live.CloseReason(); strings.Compare(reason, ``) != 0 {
		return reason
	}
	return `closed`
}

// keepTerminalAlive 周期性发送 WS ping，stop 关闭时立即退出（无 goroutine 泄漏）。
func keepTerminalAlive(writer *terminalWSWriter, stop <-chan struct{}) {
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if writer.Ping() != nil {
				return
			}
		case <-stop:
			return
		}
	}
}
