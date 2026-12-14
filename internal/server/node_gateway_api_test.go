package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"cnb.cool/liumou178/GoPanel/internal/config"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// httpDo 通过真实 HTTP 访问面板并返回 (状态码, 响应体)。
//
// 反代类断言必须走真实服务：httptest.ResponseRecorder 不实现 http.CloseNotifier，
// 而 gin 的 responseWriter 对其做了裸类型断言 —— 当请求 Context 没有取消信号时
// httputil.ReverseProxy 会走到 CloseNotifier 分支并 panic（真实服务天然带取消信号，
// 不会触发）。详见 internal/service/nodegateway 测试内的说明。
// httpReq 一次测试 HTTP 请求的参数（封装为结构体以满足参数数上限）。
type httpReq struct {
	base    string // 面板地址
	cookie  string // 登录 Cookie（匿名请求留空）
	method  string
	path    string
	body    []byte            // JSON 请求体（nil = 无）
	headers map[string]string // 附加请求头
}

func httpDo(t *testing.T, p httpReq) (int, string) {
	t.Helper()
	var reader io.Reader
	if p.body != nil {
		reader = bytes.NewReader(p.body)
	}
	req, err := http.NewRequest(p.method, p.base+p.path, reader)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if strings.Compare(p.cookie, ``) != 0 {
		req.Header.Set(`Cookie`, p.cookie)
	}
	if p.body != nil {
		req.Header.Set(`Content-Type`, `application/json`)
	}
	for k, v := range p.headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求 %s %s 失败: %v", p.method, p.path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

// newTestServer 起一个面板实例（主节点与子节点同版，只是分别扮演协议两端）。
func newTestServer(t *testing.T) *server.Server {
	t.Helper()
	return server.New(&config.Config{Server: config.Server{Port: 0}, DB: config.DB{Type: "sqlite"}, Sys: config.Sys{Env: "test"}})
}

// TestNodeAgentAndGateway 子节点 agent 协议 + 主节点资源反代端到端：
//
//	建节点（签发令牌）→ 子节点保存令牌 → 令牌错误 401 → 正确令牌 200 →
//	主节点探测在线 → 主节点反代资源接口拿到子节点结果 → 面板自身域不透传 →
//	节点不存在 404 → 清除令牌后探测离线。
func TestNodeAgentAndGateway(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "node-gateway.db"))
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

	// 未接入前：本机接入状态为未配置，agent 接口一律 401
	{
		code, out := httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodGet, path: "/api/nodeagent/self"})
		if code != http.StatusOK || !strings.Contains(out, `"configured":false`) {
			t.Fatalf("初始本机接入状态应为未配置，实际 %d: %s", code, out)
		}
		if code, _ := httpDo(t, httpReq{base: nodeURL, cookie: "", method: http.MethodGet, path: "/api/agent/status",
			headers: map[string]string{"X-Node-API-Key": "gnk_node-x_whatever"}}); code != http.StatusUnauthorized {
			t.Fatalf("未接入时 agent 接口应 401，实际 %d", code)
		}
	}

	// 子节点只填主节点地址 → 提交接入申请（此刻还没有任何凭据）
	{
		body, _ := json.Marshal(map[string]any{"master": masterURL, "address": nodeURL})
		code, out := httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodPut, path: "/api/nodeagent/self", body: body})
		if code != http.StatusOK || !strings.Contains(out, `"applied":true`) || !strings.Contains(out, `"status":"pending"`) {
			t.Fatalf("提交接入申请应成功且待审批，实际 %d: %s", code, out)
		}
	}

	// 主节点审批：创建节点并下发与节点 UUID 绑定的 Key
	var nodeUUID string
	{
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/hostnode/applies?status=pending"})
		if code != http.StatusOK {
			t.Fatalf("查询待审批应 200，实际 %d: %s", code, out)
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
		code, out = httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodPost, path: "/api/hostnode/applies/" + applyUUID + "/approve"})
		if code != http.StatusOK {
			t.Fatalf("审批应 200，实际 %d: %s", code, out)
		}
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
	}

	// 子节点领取 Key 并确认已接入
	var nodeApiKey string
	{
		code, out := httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodPost, path: "/api/nodeagent/self/refresh"})
		if code != http.StatusOK {
			t.Fatalf("刷新审批结果应 200，实际 %d: %s", code, out)
		}
		var r struct {
			Data struct {
				ApiKey   string `json:"api_key"`
				NodeUuid string `json:"node_uuid"`
			} `json:"data"`
		}
		_ = json.Unmarshal([]byte(out), &r)
		nodeApiKey = r.Data.ApiKey
		if strings.Compare(nodeApiKey, ``) == 0 || strings.Compare(r.Data.NodeUuid, nodeUUID) != 0 {
			t.Fatalf("应领取到绑定节点 UUID 的 Key: %s", out)
		}
		code, out = httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodGet, path: "/api/nodeagent/self"})
		if code != http.StatusOK || !strings.Contains(out, `"configured":true`) || !strings.Contains(out, `"master":"`+masterURL+`"`) {
			t.Fatalf("领取后状态应为已接入且记住主节点地址: %d %s", code, out)
		}
	}
	agentHeaders := map[string]string{"X-Node-API-Key": nodeApiKey}

	// 地址非法：400，且不影响已生效的接入
	{
		body, _ := json.Marshal(map[string]any{"master": "10.0.0.1:12395"})
		code, _ := httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodPut, path: "/api/nodeagent/self", body: body})
		if code != http.StatusBadRequest {
			t.Fatalf("非法主节点地址应 400，实际 %d", code)
		}
	}

	// 错误 Key：401
	if code, _ := httpDo(t, httpReq{base: nodeURL, cookie: "", method: http.MethodGet, path: "/api/agent/status",
		headers: map[string]string{"X-Node-API-Key": "gnk_" + nodeUUID + "_wrong"}}); code != http.StatusUnauthorized {
		t.Fatalf("错误 Key 应 401，实际 %d", code)
	}

	// 正确令牌：200 + 版本信息
	{
		code, out := httpDo(t, httpReq{base: nodeURL, cookie: "", method: http.MethodGet, path: "/api/agent/status", headers: agentHeaders})
		if code != http.StatusOK {
			t.Fatalf("正确令牌应 200，实际 %d: %s", code, out)
		}
		var r struct {
			Data struct {
				Version string `json:"version"`
				OS      string `json:"os"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(out), &r); err != nil || strings.Compare(r.Data.Version, "") == 0 {
			t.Fatalf("agent/status 应返回版本信息: %s (err=%v)", out, err)
		}
	}

	// 性能指标端点：200 且带回实时指标结构（主节点采样即取这个接口）
	{
		code, out := httpDo(t, httpReq{base: nodeURL, cookie: "", method: http.MethodGet, path: "/api/agent/metrics", headers: agentHeaders})
		if code != http.StatusOK {
			t.Fatalf("agent/metrics 应 200，实际 %d: %s", code, out)
		}
		if !strings.Contains(out, `"collected_at"`) || !strings.Contains(out, `"memory"`) {
			t.Fatalf("agent/metrics 应返回实时指标结构: %s", out)
		}
	}

	// 主节点探测：经令牌走通全链路 → online
	{
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check"})
		if code != http.StatusOK {
			t.Fatalf("探测应 200，实际 %d: %s", code, out)
		}
		if !strings.Contains(out, `"status":"online"`) {
			t.Fatalf("探测应 online: %s", out)
		}
	}

	// 资源反代：主节点 /api/node/<uuid>/port/list → 子节点 /api/agent/port/list
	{
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/" + nodeUUID + "/port/list"})
		if code != http.StatusOK {
			t.Fatalf("资源反代应 200，实际 %d: %s", code, out)
		}
		if !strings.Contains(out, `"code":200`) {
			t.Fatalf("资源反代应回传子节点信封: %s", out)
		}
	}

	// 首页资源统计也在资源域白名单内：切到该节点后首页数字跟随节点
	{
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/" + nodeUUID + "/dashboard/summary"})
		if code != http.StatusOK || !strings.Contains(out, `"code":200`) {
			t.Fatalf("首页统计反代应 200，实际 %d: %s", code, out)
		}
	}

	// WAF 属机器资源域：切到节点后读到的是该节点自己的 nginx / data/waf
	{
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/" + nodeUUID + "/waf/status"})
		if code != http.StatusOK || !strings.Contains(out, `"code":200`) {
			t.Fatalf("WAF 状态反代应 200，实际 %d: %s", code, out)
		}
	}

	// 主节点代管理域：应用商店 / 任务中心同样经节点反代（数据和操作都在节点侧）；
	// 配置文件在线编辑（files/file/reload）也在列——保存与重载实时落在节点上，
	// 即「修改即下发」，替代已移除的「改完再推送」二段式
	for _, path := range []string{"/store/overview", "/tasks?page=1&size=10", "/config-sync/files?kind=caddy"} {
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/" + nodeUUID + path})
		if code != http.StatusOK || !strings.Contains(out, `"code":200`) {
			t.Fatalf("代管理域 %s 反代应 200，实际 %d: %s", path, code, out)
		}
	}

	// 实时指标 WS 反代：浏览器经主节点反代取子节点票据（agent 链签发）→
	// 凭票据经主节点 WS 隧道连到子节点 metrics_stream → 首帧即收到指标帧。
	// 这条链路即「子节点 ↔ 主节点 WS 通讯」：WS 握手仍走主节点会话约束，
	// 到达子节点后由 NodeTokenAuth 与节点侧一次性票据双重校验。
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
		wsHeader := http.Header{}
		wsHeader.Set(`Cookie`, masterCookie)
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, wsHeader)
		if err != nil {
			t.Fatalf("经主节点建立 WS 隧道失败: %v", err)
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

	// 会话约束的回归契约：浏览器 WS 握手无法携带自定义请求头（Authorization /
	// EntranceCode），主节点会话链（AuthRequired）在 /node/<uuid>/... 上只能依赖
	// `gopanel_session` Cookie。没有 Cookie 的 WS 握手必须 401——否则任何匿名者
	// 都能直连受管节点的指标流。这同时解释了「REST 反代正常（带 Bearer）、
	// 浏览器 WS 失败」的现象：WS 侧只剩 Cookie 一条通道，会话 Cookie 缺失 /
	// 过期 / 未随同源 WS 携带时握手即失败。
	{
		wsURL := `ws` + strings.TrimPrefix(masterURL, `http`) + `/api/node/` + nodeUUID + `/system/metrics_stream?ticket=stale-ticket`
		conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err == nil {
			_ = conn.Close()
			t.Fatalf("无会话 Cookie 的 WS 握手应被主节点会话链拒绝，实际建立成功")
		}
		if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("无会话 Cookie 的 WS 握手应为 401，实际 %v（err=%v）", resp, err)
		}
	}

	// 面板自身域（用户接口）不透传：子节点 agent 链未挂该域 → 404。
	// 配置库同步端点（config-sync/scan 等）同属面板自身域，只在主节点本机链开放。
	{
		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/" + nodeUUID + "/user/info"})
		if code != http.StatusNotFound {
			t.Fatalf("面板自身域应 404，实际 %d: %s", code, out)
		}
		code, _ = httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/" + nodeUUID + "/config-sync/scan"})
		if code != http.StatusNotFound {
			t.Fatalf("配置库同步端点不应在 agent 链开放，实际 %d", code)
		}
	}

	// 清除子节点令牌后：主节点探测回退 offline（边界：清除即断链）。
	//
	// 这一步同时让本面板恢复「主节点」身份：本用例把主节点与子节点跑在同一个
	// 面板实例上（共用一份库），而新规则规定「已被上级纳管的子节点不再接收
	// 其他节点的加入申请」，不解除接入就无法继续模拟主节点受理新申请。
	{
		code, out := httpDo(t, httpReq{base: nodeURL, cookie: nodeCookie, method: http.MethodDelete, path: "/api/nodeagent/self"})
		if code != http.StatusOK {
			t.Fatalf("清除接入令牌应 200，实际 %d: %s", code, out)
		}
		_, out = httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check"})
		if !strings.Contains(out, `"status":"offline"`) {
			t.Fatalf("清除令牌后应 offline，实际 %s", out)
		}
	}

	// 历史指标接口：采样循环在测试里不会跑，直接造一条样本验证查询链路。
	//
	// 刻意用一台「只注册不检查」的节点：另一台的「检查」会触发异步补采，
	// 样本数随实现细节变化，断言会变得不确定。
	{
		metricsUUID, _ := issueAndRegisterNode(t, issueNodeParams{
			base: masterURL, cookie: masterCookie, address: "http://127.0.0.1:1", hostname: `node-metrics`,
		})

		db, err := store.GetDB()
		if err != nil {
			t.Fatalf("数据库未就绪: %v", err)
		}
		row := &hostnodedata.NodeMetric{
			NodeUuid:    metricsUUID,
			CollectedAt: uint(time.Now().Unix()),
			CPUPercent:  12.5,
			MemPercent:  33.5,
		}
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("写入样本失败: %v", err)
		}

		code, out := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/hostnode/" + metricsUUID + "/metrics?range=1h"})
		if code != http.StatusOK {
			t.Fatalf("历史指标应 200，实际 %d: %s", code, out)
		}
		if !strings.Contains(out, `"sample_count":1`) || !strings.Contains(out, `"cpu_percent":12.5`) {
			t.Fatalf("历史指标应回传聚合结果: %s", out)
		}
		// 非法区间：明确 400，不静默回退
		code, _ = httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/hostnode/" + metricsUUID + "/metrics?range=3h"})
		if code != http.StatusBadRequest {
			t.Fatalf("非法区间应 400，实际 %d", code)
		}
	}

	// 不存在的节点 → 404
	{
		code, _ := httpDo(t, httpReq{base: masterURL, cookie: masterCookie, method: http.MethodGet, path: "/api/node/00000000-0000-0000-0000-000000000000/port/list"})
		if code != http.StatusNotFound {
			t.Fatalf("不存在的节点应 404，实际 %d", code)
		}
	}

}
