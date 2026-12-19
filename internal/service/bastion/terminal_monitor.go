// terminal_monitor.go 会话旁观：只读转发终端输出，不接受任何键盘输入。
package bastion

import (
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// ServeSessionMonitor 处理旁观请求：核销旁观票据 → 升级 WS → 只读转发。
// 升级前的失败以 error 返回；升级成功后接管连接并返回 nil。
//
// 说明：旁观只能看到「加入之后」的输出（不加壳终端无法回放历史屏幕），
// 需要完整过程请使用会话录制回放。
func ServeSessionMonitor(w http.ResponseWriter, r *http.Request) error {
	if err := RequireFeatureEnabled(); err != nil {
		return err
	}
	sessionID, err := ConsumeMonitorTicket(r.URL.Query().Get(`ticket`))
	if err != nil {
		return err
	}
	live, ok := OnlineSession(sessionID)
	if !ok {
		return ErrSessionOffline
	}
	ws, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	defer func() { _ = ws.Close() }()

	key, err := newSessionID()
	if err != nil {
		return nil
	}
	mw := newWSWriter(ws)
	remove := live.AddMonitor(key, mw.writeBinary)
	defer remove()

	done := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(done) }) }

	go monitorReadLoop(ws, stop)
	go monitorPingLoop(mw, done)

	select {
	case <-done:
	case <-live.Closed():
	case <-r.Context().Done():
	}
	return nil
}

// monitorReadLoop 读取（并丢弃）旁观端输入——旁观是只读通道。
func monitorReadLoop(ws *websocket.Conn, stop func()) {
	defer stop()
	ws.SetReadLimit(wsMaxMessage)
	_ = ws.SetReadDeadline(time.Now().Add(wsPongWait))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(wsPongWait))
	})
	for {
		if _, _, err := ws.ReadMessage(); err != nil {
			return
		}
	}
}

// monitorPingLoop 定期发送 ping，写失败即结束旁观。
func monitorPingLoop(mw *wsWriter, done <-chan struct{}) {
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := mw.writePing(); err != nil {
				return
			}
		}
	}
}
