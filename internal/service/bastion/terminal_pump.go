// terminal_pump.go 终端双向泵：桥接 WebSocket 与 SSH 会话，直到任一侧结束。
package bastion

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"github.com/gorilla/websocket"
)

// sessionCloseState 会话结束状态（泵协程写、调用方收尾读，均在主协程收敛）。
type sessionCloseState struct {
	By  string // 结束方式（user/admin/error/idle）
	Err string // 结束原因（可读描述）
}

// mark 记录结束方式与可读原因。
func (s *sessionCloseState) mark(by string) {
	s.By, s.Err = by, ``
}

// runTerminalPumps 启动各向泵并在首选事件到达时收敛，返回前关闭 stdin 促使远端 Shell 退出。
func runTerminalPumps(p *terminalPumpParams) {
	wsw := newWSWriter(p.WS)
	// 连接建立后立刻下发水印配置（禁用时不发），前端收到即叠加浮层
	pushWatermark(wsw, p.Live)
	sshClosed := make(chan error, 2)
	go pumpSSHOutput(wsw, p.Stdout, p.Live, sshClosed)
	go func() { sshClosed <- p.Session.Wait() }()

	wsDone := make(chan struct{})
	go pumpWSInput(&wsInputParams{
		WS: p.WS, Stdin: p.Stdin, Session: p.Session, Live: p.Live,
		Writer: wsw, Guard: NewCommandGuard(p.Live), Done: wsDone,
	})

	pingDone := make(chan struct{})
	go pumpWSPing(wsw, pingDone)
	defer close(pingDone)

	select {
	case <-wsDone:
		p.Closed.mark(bastiondata.CloseBySelf)
	case err := <-sshClosed:
		_ = err
		p.Closed.mark(bastiondata.CloseBySelf)
	case <-p.Live.Closed():
		// 管理员强制下线 / 空闲超时
		p.Closed.mark(p.Live.CloseReason())
	case <-p.Req.Context().Done():
		p.Closed.mark(bastiondata.CloseBySelf)
	}
	// 关闭 stdin 促使远端 Shell 收到 EOF 退出，连带释放 SSH 连接
	_ = p.Stdin.Close()
}

// pumpSSHOutput SSH 输出 → 录制 + 旁观 + 浏览器。
func pumpSSHOutput(wsw *wsWriter, stdout io.Reader, live *LiveSession, sshClosed chan<- error) {
	buf := make([]byte, 8192)
	for {
		n, readErr := stdout.Read(buf)
		if n > 0 {
			frame := buf[:n]
			live.WriteOutput(frame) // 录制落盘 + 分发给旁观者
			if werr := wsw.writeBinary(frame); werr != nil {
				sshClosed <- werr
				return
			}
		}
		if readErr != nil {
			sshClosed <- readErr
			return
		}
	}
}

// pumpWSInput 浏览器输入 → SSH stdin；文本帧为 resize 控制消息，二进制帧为键盘输入。
func pumpWSInput(p *wsInputParams) {
	defer close(p.Done)
	p.WS.SetReadLimit(wsMaxMessage)
	_ = p.WS.SetReadDeadline(time.Now().Add(wsPongWait))
	p.WS.SetPongHandler(func(string) error {
		return p.WS.SetReadDeadline(time.Now().Add(wsPongWait))
	})
	for {
		msgType, data, err := p.WS.ReadMessage()
		if err != nil {
			return
		}
		p.Live.Touch()
		if msgType == websocket.TextMessage {
			var rm resizeMessage
			if json.Unmarshal(data, &rm) == nil && strings.Compare(rm.Type, `resize`) == 0 &&
				validTerminalSize(rm.Cols, rm.Rows) {
				_ = p.Session.WindowChange(rm.Rows, rm.Cols)
				p.Live.Resize(rm.Cols, rm.Rows)
				continue
			}
		}
		guard := p.Guard
		if guard == nil {
			guard = NewCommandGuard(p.Live)
			p.Guard = guard
		}
		// 命令守卫：命中敏感规则时本帧不写入 SSH 通道，只回写拦截提示
		if rejected := guard.Reject(data); strings.Compare(rejected, ``) != 0 {
			p.reject(rejected)
			continue
		}
		if _, err := p.Stdin.Write(data); err != nil {
			return
		}
	}
}

// reject 向浏览器回写拦截提示（清行 + 黄字说明），不写入 SSH 通道。
func (p *wsInputParams) reject(line string) {
	msg := fmt.Sprintf("\r\n\x1b[33m[堡垒机] 命令已被拦截，未发送到目标主机\x1b[0m\r\n\x1b[2m%s\x1b[0m\r\n",
		truncateRunes(line, 120))
	if p.Writer != nil {
		_ = p.Writer.writeBinary([]byte(cmdRejectClear + msg))
	}
}

// pumpWSPing 保活 ping（与输出泵共享连接，经 wsWriter 串行化写）。
func pumpWSPing(wsw *wsWriter, done <-chan struct{}) {
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := wsw.writePing(); err != nil {
				return
			}
		}
	}
}

// validTerminalSize 终端尺寸合法性（2..500，与 query 解析保持同一口径）。
func validTerminalSize(cols, rows int) bool {
	return cols >= 2 && cols <= 500 && rows >= 2 && rows <= 500
}
