// bridge_test.go WS 桥：浏览器 Upgrade 与隧道帧之间的双向透传，以及断开收敛。
package nodetunnel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

// bridgeCount 当前连接上挂着的桥数量（测试断言用，需持锁读）。
func bridgeCount(c *Conn) int {
	c.bridgesMu.Lock()
	defer c.bridgesMu.Unlock()
	return len(c.bridges)
}

// TestTunnelWebSocketBridge WS 桥全链路：浏览器 Upgrade → ws_open → 子节点拨号
// 本机 agent WS → 双向数据帧原样透传 → 浏览器断开后两端桥都收敛。
//
// 这条链路承载实时指标流 / 容器终端 / 日志流，与「主节点直接反代 Upgrade」
// 必须语义等价：任何一端的关闭都必须让另一端跟着收敛，不能留下半挂的桥。
func TestTunnelWebSocketBridge(t *testing.T) {
	master, child := newTunnelPair(t)

	// 子节点本机 agent WS：原样回显收到的一切数据帧
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgradeWS(w, r)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close() }()
		for {
			mt, data, readErr := ws.ReadMessage()
			if readErr != nil {
				return
			}
			if writeErr := ws.WriteMessage(mt, data); writeErr != nil {
				return
			}
		}
	}))
	t.Cleanup(echo.Close)

	opened := make(chan *nd.WSOpen, 1)
	child.SetWSOpenHandler(func(_ context.Context, open *nd.WSOpen, sid string) error {
		local, _, err := websocket.DefaultDialer.Dial(
			`ws`+strings.TrimPrefix(echo.URL, `http`)+open.Path, nil)
		if err != nil {
			return err
		}
		child.BridgeFromChild(sid, local)
		// 桥挂上之后再放行浏览器写帧：ws_open 之后、桥就绪之前的 ws_data 会被
		// 丢弃（协议面只有 server-push 语义，节点总是在桥就绪后才推送首帧）
		opened <- open
		return nil
	})

	// 主节点浏览器面：与网关一样把 Upgrade 交给 ServeUpgrade
	browserSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		master.ServeUpgrade(w, r, `/api/agent/system/metrics_stream`)
	}))
	t.Cleanup(browserSrv.Close)

	browser, _, err := websocket.DefaultDialer.Dial(
		`ws`+strings.TrimPrefix(browserSrv.URL, `http`)+`/?ticket=t-1`, nil)
	if err != nil {
		t.Fatalf("浏览器侧 Upgrade 失败: %v", err)
	}
	t.Cleanup(func() { _ = browser.Close() })

	select {
	case open := <-opened:
		if strings.Compare(open.Path, `/api/agent/system/metrics_stream`) != 0 {
			t.Fatalf("ws_open 路径应为目标 agent WS，实际 %s", open.Path)
		}
		if strings.Compare(open.Query, `ticket=t-1`) != 0 {
			t.Fatalf("查询串应随桥传递（票据由节点核销），实际 %s", open.Query)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("子节点未收到 ws_open 帧")
	}

	// 双向透传：浏览器 → 隧道 → 子节点本机 WS → 回显 → 隧道 → 浏览器
	payload := []byte(`{"event":"metrics","cpu":1.5}`)
	if err := browser.WriteMessage(websocket.TextMessage, payload); err != nil {
		t.Fatalf("浏览器写帧失败: %v", err)
	}
	_ = browser.SetReadDeadline(time.Now().Add(3 * time.Second))
	mt, data, err := browser.ReadMessage()
	if err != nil {
		t.Fatalf("浏览器读帧失败: %v", err)
	}
	if mt != websocket.TextMessage || strings.Compare(string(data), string(payload)) != 0 {
		t.Fatalf("桥透传内容不符: mt=%d data=%s", mt, data)
	}

	// 浏览器断开 → 两端桥收敛（不残留半挂桥）
	_ = browser.Close()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if bridgeCount(master) == 0 && bridgeCount(child) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("浏览器断开后桥应两端收敛，实际 master=%d child=%d",
				bridgeCount(master), bridgeCount(child))
		}
		time.Sleep(20 * time.Millisecond)
	}
}
