// bridge_pump.go 会话建立后的双向泵接与诊断快照。
//
// 与 bridge.go 分开的原因：bridge.go 负责「核销票据 → 准备后端 → 升级 → 收尾日志」
// 这条生命周期，这里负责「连上之后两个方向各发生什么、失败原因怎么留住」。
// 两者的变更原因不同（一个跟着准入与握手协议走，一个跟着传输与可观测性走）。
package desktop

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// pumpDiag 泵接过程的诊断快照（会话结束时一次性打印）。
//
// 单独收一份的原因：pump 函数里的 err 原先被直接丢弃，于是「guacd 报了什么」
// 只存在于浏览器的报错页上 —— 服务端日志里只剩建立/结束两行，事后无从定位。
type pumpDiag struct {
	mu       sync.Mutex
	opcode   string // 最后一条下发的指令
	guacdErr string // 网关侧错误（含 guacd 的 error 原文）
	wsErr    string // 浏览器侧错误
}

func (d *pumpDiag) setOpcode(opcode string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.opcode = opcode
	d.mu.Unlock()
}

func (d *pumpDiag) setGuacdError(message string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.guacdErr = message
	d.mu.Unlock()
}

func (d *pumpDiag) setWSError(message string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.wsErr = message
	d.mu.Unlock()
}

func (d *pumpDiag) lastOpcode() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.opcode
}

func (d *pumpDiag) guacdError() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.guacdErr
}

func (d *pumpDiag) wsError() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.wsErr
}

// pumpGuacdToWS guacd 指令 → WS 文本帧；握手指令与 nop 不下发。
func pumpGuacdToWS(session *guacdSession, writer *wsWriter, diag *pumpDiag) chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			instruction, err := session.Read()
			if err != nil {
				diag.setGuacdError(err.Error())
				return
			}
			diag.setOpcode(instruction.Opcode)
			switch instruction.Opcode {
			case `args`, `ready`:
				continue
			case `nop`:
				// Guacamole 协议要求 nop 的接收方回送一条 nop（双方以此确认
				// 对端存活）。浏览器侧的保活走隧道内部 ping（由 pumpWSToGuacd
				// 过滤），到不了 guacd —— 本桥代为应答，否则画面静止时 guacd
				// 侧只发不收，链路可能在空闲期被网关掐断。
				if err := session.write([]byte(NewInstruction(`nop`).Encode())); err != nil {
					diag.setGuacdError(err.Error())
					return
				}
				continue
			case `error`:
				// guacd 的原文是唯一说得清病因的东西（VNC 拒绝 / 口令不对 /
				// 容器里的 127.0.0.1 指向自身）。照样转发给浏览器（前端会展示
				// 并主动断开），同时留在诊断快照里。
				diag.setGuacdError(`网关返回 error：` + instructionErrorText(instruction))
			}
			if err := writer.writeText(instruction.Encode()); err != nil {
				diag.setWSError(err.Error())
				return
			}
		}
	}()
	return done
}

// pumpWSToGuacd WS 文本帧 → guacd（浏览器侧已是完整指令，原样转发）。
func pumpWSToGuacd(ws *websocket.Conn, session *guacdSession, diag *pumpDiag) chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ws.SetReadLimit(desktopMaxMessage)
		_ = ws.SetReadDeadline(time.Now().Add(desktopPongWait))
		ws.SetPongHandler(func(string) error {
			return ws.SetReadDeadline(time.Now().Add(desktopPongWait))
		})
		for {
			msgType, data, err := ws.ReadMessage()
			if err != nil {
				diag.setWSError(err.Error())
				return
			}
			if msgType != websocket.TextMessage || len(data) == 0 {
				continue
			}
			// 隧道内部帧（空 opcode，形如 `0.,4.ping,...;`）只服务于 JS 侧的
			// 保活/握手，guacd 不认识，直接丢弃，避免污染协议流。
			if isTunnelInternalFrame(data) {
				continue
			}
			if err := session.writeRaw(data); err != nil {
				diag.setGuacdError(err.Error())
				return
			}
		}
	}()
	return done
}
