package server_test

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// init 初始化全局日志：隧道拨号 / 握手 / 连接异常与 gin Recovery 的 panic 栈
// 都走 zap 输出，测试里需要看到它们才能定位隧道链路问题。
func init() {
	logger.Init()
	_ = user.New() //nolint:govet -- 触发 user 包初始化（无副作用）
}

// runTestPanel 起一台面板实例并监听随机回环端口（真实 HTTP 服务）。
//
// 与 newTestServer + httptest.NewServer 的差别：配置中的 Server.Port 会被设为
// 真实监听端口。子节点隧道客户端的 WS 桥需要回环拨号「面板本机端口」，而
// httptest 的随机端口无法反向注入配置——这里先占住端口再装配，端口就是
// 本面板的真实端口，隧道 REST 与 WS 桥都在测试里可完整走通。
func runTestPanel(t *testing.T) (*server.Server, string) {
	t.Helper()
	l, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	srv := server.New(&config.Config{
		Server: config.Server{Port: port},
		DB:     config.DB{Type: `sqlite`},
		Sys:    config.Sys{Env: `test`},
	})
	base := `http://127.0.0.1:` + strconv.Itoa(port)
	go func() { _ = http.Serve(l, srv.Engine) }() //nolint:gosec -- 测试面板监听回环
	t.Cleanup(func() { _ = l.Close() })
	return srv, base
}

// TestNodeTunnelReverseProxy 节点反向隧道端到端：
//
//	子节点接入主节点 → 隧道自动建立（子节点主动拨号）→ 即使主节点登记的
//	节点地址不可达（模拟 NAT / 防火墙背后，主节点无法主动连接），资源反代
//	与在线探测仍全部可用——数据来自隧道而不是主动拨号。
func TestNodeTunnelReverseProxy(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "node-tunnel.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(operationlog.Reset)
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	settings.ResetStoreSettingsCacheForTest()
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if err := user.New().CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}

	master, masterURL := runTestPanel(t)
	node, nodeURL := runTestPanel(t)
	masterCookie := proxyLogin(t, master.Engine)
	nodeCookie := proxyLogin(t, node.Engine)

	// 子节点提交接入申请 → 主节点审批 → 领取节点专属 Key
	var nodeUUID string
	{
		body, _ := json.Marshal(map[string]any{"master": masterURL, "address": nodeURL})
		code, out := httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodPut, path: "/api/nodeagent/self", body: body})
		if code != http.StatusOK || !strings.Contains(out, `"applied":true`) {
			t.Fatalf("提交接入申请应成功，实际 %d: %s", code, out)
		}
		code, out = httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/hostnode/applies?status=pending"})
		if code != http.StatusOK {
			t.Fatalf("查询待审批应 200，实际 %d", code)
		}
		var list struct {
			Data struct {
				List []struct {
					Uuid string `json:"uuid"`
				} `json:"items"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(out), &list); err != nil || len(list.Data.List) == 0 {
			t.Fatalf("待审批列表应有记录: %s (err=%v)", out, err)
		}
		applyUUID := list.Data.List[0].Uuid
		_, out = httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodPost, path: "/api/hostnode/applies/" + applyUUID + "/approve"})
		var approved struct {
			Data struct {
				Uuid string `json:"uuid"`
			} `json:"data"`
		}
		_ = json.Unmarshal([]byte(out), &approved)
		nodeUUID = approved.Data.Uuid
		if strings.Compare(nodeUUID, ``) == 0 {
			t.Fatalf("审批应返回节点 UUID: %s", out)
		}

		// 把节点登记地址改成必然不可达：之后的任何成功都只能来自隧道
		body, _ = json.Marshal(map[string]any{"name": "nat-node", "address": "http://127.0.0.1:1"})
		code, out = httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodPut, path: "/api/hostnode/" + nodeUUID, body: body})
		if code != http.StatusOK {
			t.Fatalf("更新节点地址应 200，实际 %d: %s", code, out)
		}

		// 子节点领取 Key（此时自动隧道客户端开始拨号）
		code, out = httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodPost, path: "/api/nodeagent/self/refresh"})
		if code != http.StatusOK || !strings.Contains(out, `"api_key"`) {
			t.Fatalf("领取 Key 应成功，实际 %d: %s", code, out)
		}
	}

	// 等待子节点出站隧道建立：轮询资源反代直到能拿到子节点结果。
	// 节点地址不可达时直连必然 502，只有隧道建立后才会 200——
	// 这同时证明「数据来自隧道」而非主动拨号。
	{
		deadline := time.Now().Add(20 * time.Second)
		for {
			code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/" + nodeUUID + "/system/overview"})
			if code == http.StatusOK && strings.Contains(out, `"code":200`) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("隧道建立超时：反代仍 %d：%s", code, out)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}

	// 在线探测同样经隧道：直连目标不可达，online 只能是隧道给的结论
	{
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check"})
		if code != http.StatusOK || !strings.Contains(out, `"status":"online"`) {
			t.Fatalf("经隧道探测应 online，实际 %d: %s", code, out)
		}
	}

	// 实时指标 WS 经隧道桥：浏览器 → 主节点 → 子节点本机 agent WS，首帧即指标
	{
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodPost, path: "/api/node/" + nodeUUID + "/system/metrics_ticket"})
		if code != http.StatusOK {
			t.Fatalf("经反代签发票据应 200，实际 %d: %s", code, out)
		}
		var ticketBody struct {
			Data struct {
				Ticket string `json:"ticket"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(out), &ticketBody); err != nil || strings.Compare(ticketBody.Data.Ticket, ``) == 0 {
			t.Fatalf("应返回一次性票据: %s (err=%v)", out, err)
		}
		wsURL := `ws` + strings.TrimPrefix(masterURL, `http`) + `/api/node/` + nodeUUID + `/system/metrics_stream?ticket=` + url.QueryEscape(ticketBody.Data.Ticket)
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{`Cookie`: []string{masterCookie}})
		if err != nil {
			t.Fatalf("经隧道建立 WS 桥失败: %v", err)
		}
		defer func() { _ = conn.Close() }()
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("读取指标首帧失败: %v", err)
		}
		if !strings.Contains(string(msg), `"event":"metrics"`) {
			t.Fatalf("首帧应为指标帧: %s", string(msg))
		}
	}

	// 隧道端点鉴权（IP 白名单 + 令牌的另类鉴权回归）：
	// 没有节点 Key 的隧道连接一律 403，谁也不能借用隧道端点
	{
		wsURL := `ws` + strings.TrimPrefix(masterURL, `http`) + `/api/agent/tunnel`
		for _, header := range []http.Header{
			{},
			{`X-Node-API-Key`: []string{`gnk_` + nodeUUID + `_invalid`}},
		} {
			conn, resp, err := websocket.DefaultDialer.Dial(wsURL, header)
			if err == nil {
				_ = conn.Close()
				t.Fatalf("无有效节点 Key 的隧道连接应被拒绝，实际建立成功")
			}
			if resp == nil || resp.StatusCode != http.StatusForbidden {
				t.Fatalf("无有效节点 Key 的隧道连接应为 403，实际 %v（err=%v）", resp, err)
			}
		}
	}

	// 解除接入后隧道断开：不可达地址下反代必然失败（隧道是唯一通道）
	{
		code, _ := httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodDelete, path: "/api/nodeagent/self"})
		if code != http.StatusOK {
			t.Fatalf("解除接入应 200，实际 %d", code)
		}
		deadline := time.Now().Add(10 * time.Second)
		for {
			code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/" + nodeUUID + "/port/list"})
			// 隧道断开 → 直连 502；隧道半挂但子节点已无 Key → 401（信封透传）。
			// 两者都是「失败」：隧道必须不再是可用通道
			if code == http.StatusBadGateway || code == http.StatusUnauthorized {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("解除接入后反代应失败，实际 %d: %s", code, out)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
}
