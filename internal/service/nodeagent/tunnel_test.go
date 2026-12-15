package nodeagent

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
)

// tunnelTestUpgrader 模拟主节点对子节点出站隧道的 WS 升级（放开 Origin 检查）。
var tunnelTestUpgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

// testTunnelMaster 起一个模拟主节点：受理 /api/agent/tunnel（校验节点专属 Key），
// 升级为 WS 后登记到注册表并进入读循环。
func testTunnelMaster(t *testing.T, nodeUuid, apiKey string) (*httptest.Server, *nodetunnelsvc.Registry) {
	t.Helper()
	reg := nodetunnelsvc.NewRegistry()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.URL.Path, nodeagentdata.APIPrefix+nd.TunnelPath) != 0 {
			http.NotFound(w, r)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(nodeagentdata.HeaderAPIKey)), []byte(apiKey)) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		ws, err := tunnelTestUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		conn := nodetunnelsvc.NewConn(nodeUuid, ws)
		reg.Advertise(nodeUuid, conn)
		_ = conn.Send(&nd.Message{Kind: nd.KindHello, Hello: &nd.Hello{Protocol: nd.ProtocolVersion}})
		conn.ReadLoop()
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(reg.Shutdown)
	return srv, reg
}

// waitTunnelConn 轮询注册表直到指定节点的活跃隧道出现。
func waitTunnelConn(t *testing.T, reg *nodetunnelsvc.Registry, uuid string, timeout time.Duration) *nodetunnelsvc.Conn {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if conn := reg.Conn(uuid); conn != nil {
			return conn
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("隧道未在 %v 内建立（uid=%s）", timeout, uuid)
	return nil
}

// TestTunnelClientDialAndRetry 子节点隧道客户端的端到端链路：
//
//	保存凭证 → 出站拨号（Key 校验通过由模拟主节点受理）→ registry 在线 →
//	REST 请求经隧道在子节点进程内执行并返回 → 连接断开后指数退避自动重建。
func TestTunnelClientDialAndRetry(t *testing.T) {
	svc := newTestService(t)
	const nodeUuid = `node-uuid-tunnel`
	apiKey := newTestAPIKey(nodeUuid, `11223344556677aabb`)
	if err := svc.saveAPIKey(nodeUuid, apiKey); err != nil {
		t.Fatalf("保存凭证失败: %v", err)
	}
	masterSrv, reg := testTunnelMaster(t, nodeUuid, apiKey)
	if _, err := svc.SetJoin(masterSrv.URL); err != nil {
		t.Fatalf("保存主节点地址失败: %v", err)
	}

	// 本机 agent 链：进程内执行时按本机 Key 校验（对齐 NodeTokenAuth 语义）
	engine := gin.New()
	engine.GET(nodeagentdata.APIPrefix+`/status`, func(c *gin.Context) {
		if strings.Compare(c.GetHeader(nodeagentdata.HeaderAPIKey), apiKey) != 0 {
			c.JSON(http.StatusUnauthorized, gin.H{`message`: `unauthorized`})
			return
		}
		c.JSON(http.StatusOK, gin.H{`status`: `ok`})
	})
	svc.SetLocalEngine(engine)
	svc.StartTunnel()
	t.Cleanup(svc.StopTunnel)

	// 1) 出站拨号：模拟主节点收到连接并登记
	conn := waitTunnelConn(t, reg, nodeUuid, 5*time.Second)

	// 2) REST 往返：req → 隧道 → 子节点进程内执行 → resp 原路返回
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	resp, err := conn.RoundTrip(ctx, &nd.Req{Method: http.MethodGet, Path: nodeagentdata.APIPrefix + `/status`})
	if err != nil {
		t.Fatalf("隧道 REST 往返失败: %v", err)
	}
	if resp == nil || resp.Code != http.StatusOK {
		t.Fatalf("状态接口应经隧道回 200，实际 %+v", resp)
	}

	// 3) 断开后自动重连（指数退避首轮 2s）
	reg.Remove(nodeUuid)
	reconnected := waitTunnelConn(t, reg, nodeUuid, 12*time.Second)
	if reconnected == conn {
		t.Fatalf("断开后应建立新连接，而不是复用旧对象")
	}
}

// TestTunnelClientWSBridge 子节点 WS 桥：主节点发 ws_open → 子节点用本机 Key
// 回环拨号本机 agent WS → 双向透传。实时指标流 / 容器终端都走这条路径。
func TestTunnelClientWSBridge(t *testing.T) {
	svc := newTestService(t)
	const nodeUuid = `node-uuid-ws-bridge`
	apiKey := newTestAPIKey(nodeUuid, `aabbccddeeff0011`)
	if err := svc.saveAPIKey(nodeUuid, apiKey); err != nil {
		t.Fatalf("保存凭证失败: %v", err)
	}

	// 本机 agent WS：校验 Key 后主动推一帧，随后原样回显
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc(nodeagentdata.APIPrefix+`/stream`, func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.Header.Get(nodeagentdata.HeaderAPIKey), apiKey) != 0 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close() }()
		if err := ws.WriteMessage(websocket.TextMessage, []byte(`{"event":"metrics"}`)); err != nil {
			return
		}
		for {
			mt, data, readErr := ws.ReadMessage()
			if readErr != nil {
				return
			}
			if writeErr := ws.WriteMessage(mt, data); writeErr != nil {
				return
			}
		}
	})
	localSrv := httptest.NewServer(mux)
	t.Cleanup(localSrv.Close)
	parsed, err := url.Parse(localSrv.URL)
	if err != nil {
		t.Fatalf("解析本机地址失败: %v", err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatalf("解析本机端口失败: %v", err)
	}
	svc.SetLocalPort(port)

	masterSrv, reg := testTunnelMaster(t, nodeUuid, apiKey)
	if _, err := svc.SetJoin(masterSrv.URL); err != nil {
		t.Fatalf("保存主节点地址失败: %v", err)
	}
	svc.StartTunnel()
	t.Cleanup(svc.StopTunnel)
	masterSide := waitTunnelConn(t, reg, nodeUuid, 8*time.Second)

	// 主节点侧浏览器面：把 Upgrade 交给 ServeUpgrade（与网关行为一致）
	browserSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		masterSide.ServeUpgrade(w, r, nodeagentdata.APIPrefix+`/stream`)
	}))
	t.Cleanup(browserSrv.Close)
	browser, _, err := websocket.DefaultDialer.Dial(`ws`+strings.TrimPrefix(browserSrv.URL, `http`)+`/`, nil)
	if err != nil {
		t.Fatalf("浏览器侧 Upgrade 失败: %v", err)
	}
	defer func() { _ = browser.Close() }()

	// 首帧来自子节点本机 agent WS（证明桥已建立且 Key 已注入）
	_ = browser.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, first, err := browser.ReadMessage()
	if err != nil {
		t.Fatalf("读取桥首帧失败: %v", err)
	}
	if !strings.Contains(string(first), `"event":"metrics"`) {
		t.Fatalf("首帧应来自本机 agent WS，实际 %s", first)
	}

	// 反向：浏览器写 → 子节点本机回显 → 回到浏览器
	if err := browser.WriteMessage(websocket.TextMessage, []byte(`ping`)); err != nil {
		t.Fatalf("浏览器写帧失败: %v", err)
	}
	_ = browser.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, echo, err := browser.ReadMessage()
	if err != nil {
		t.Fatalf("读取回显帧失败: %v", err)
	}
	if strings.Compare(string(echo), `ping`) != 0 {
		t.Fatalf("回显内容不符: %s", echo)
	}
}

// TestTunnelWSURL 主节点地址规整：http→ws / https→wss、保留部署前缀、
// 丢弃查询串与片段，非法 scheme 与空地址一律报错（不静默兜底）。
func TestTunnelWSURL(t *testing.T) {
	cases := []struct {
		name   string
		master string
		want   string
		fail   bool
	}{
		{`纯 IP + 端口`, `http://1.2.3.4:12395`, `ws://1.2.3.4:12395/api/agent/tunnel`, false},
		{`HTTPS`, `https://panel.example.com`, `wss://panel.example.com/api/agent/tunnel`, false},
		{`部署前缀 + 尾斜杠 + 查询串`, `https://panel.example.com/admin/?a=1`, `wss://panel.example.com/admin/api/agent/tunnel`, false},
		{`非法 scheme`, `ftp://panel.example.com`, ``, true},
		{`缺主机`, `http://`, ``, true},
		{`空串`, ``, ``, true},
	}
	for _, tc := range cases {
		got, err := tunnelWSURL(tc.master)
		if tc.fail {
			if err == nil {
				t.Errorf("%s: 应报错，实际得到 %s", tc.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: 不应报错，实际 %v", tc.name, err)
			continue
		}
		if strings.Compare(got, tc.want) != 0 {
			t.Errorf("%s: 期望 %s，实际 %s", tc.name, tc.want, got)
		}
	}
}

// TestNextBackoff 退避序列：2s 起翻倍，封顶 30s 后保持恒定频率重试。
func TestNextBackoff(t *testing.T) {
	delay := tunnelRetryBase
	var got []time.Duration
	for i := 0; i < 6; i++ {
		delay = nextBackoff(delay)
		got = append(got, delay)
	}
	want := []time.Duration{4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, 30 * time.Second, 30 * time.Second}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("退避序列不符：%v", got)
		}
	}
}

// TestIsSelfMaster 自连自识别：回环地址 + 本机端口才判为「自己」，
// 指向别的端口 / 别的机器都照常拨号（否则会误杀真实隧道）。
func TestIsSelfMaster(t *testing.T) {
	svc := newTestService(t)
	svc.SetLocalPort(12395)
	cases := []struct {
		master string
		want   bool
	}{
		{`http://127.0.0.1:12395`, true},
		{`http://localhost:12395`, true},
		{`http://[::1]:12395`, true},
		{`http://127.0.0.1:12396`, false},
		{`http://10.0.0.9:12395`, false},
		{`not-a-url`, false},
		{``, false},
	}
	for _, tc := range cases {
		if got := svc.isSelfMaster(tc.master); got != tc.want {
			t.Errorf("isSelfMaster(%q) = %v, want %v", tc.master, got, tc.want)
		}
	}
}

// TestTunnelRequestGuards 进程内执行入参兜底：nil 请求 400、本机路由未就绪
// 503，且都以统一信封返回（主节点侧据此分辨「谁的错」）。
func TestTunnelRequestGuards(t *testing.T) {
	svc := newTestService(t)
	if resp := svc.tunnelRequest(context.Background(), nil); resp == nil || resp.Code != http.StatusBadRequest {
		t.Fatalf("nil 请求应 400，实际 %+v", resp)
	}
	resp := svc.tunnelRequest(context.Background(), &nd.Req{Id: `r1`, Method: http.MethodGet, Path: `/api/agent/status`})
	if resp == nil || resp.Code != http.StatusServiceUnavailable || strings.Compare(resp.Id, `r1`) != 0 {
		t.Fatalf("引擎未注入应 503 且回填请求 ID，实际 %+v", resp)
	}
	if !strings.Contains(string(resp.Body), `本机路由未就绪`) {
		t.Fatalf("错误信封应说明原因，实际 %s", resp.Body)
	}
}
