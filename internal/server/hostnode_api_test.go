package server_test

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// fakeAgent 模拟一台子节点的 /api/agent/* 端点：
// 只认当前专属 API Key（Key 由被测主节点在审批时生成，测试在领取后回填）。
type fakeAgent struct {
	mu      sync.Mutex
	token   string
	hits    int
	lastCfg string
}

func (f *fakeAgent) setToken(t string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.token = t
}

func (f *fakeAgent) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	expected := f.token
	f.mu.Unlock()
	if strings.Compare(expected, "") == 0 || strings.Compare(r.Header.Get("X-Node-API-Key"), expected) != 0 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	f.hits++
	f.mu.Unlock()
	if strings.HasSuffix(r.URL.Path, "/config") {
		_, _ = w.Write([]byte(`{"code":200,"data":{"path":"/tmp/x","size":1}}`))
		return
	}
	_, _ = w.Write([]byte(`{"code":200,"data":{"version":"v1.0","os":"linux","arch":"arm64"}}`))
}

// issueNodeParams 申请 → 审批 → 领取 Key 一步到位的参数（封装成结构体以符合参数个数门禁）。
type issueNodeParams struct {
	base     string // 主节点地址（httptest）
	cookie   string // 主节点登录会话
	address  string // 节点自报的可访问地址
	hostname string // 节点自报的主机名
}

// issueAndRegisterNode 走新的接入流程：节点提交申请 → 主节点审批 → 领取专属 API Key。
// 返回节点 uuid 与 API Key 明文——模拟「节点自己完成申请并被主节点批准」。
func issueAndRegisterNode(t *testing.T, p issueNodeParams) (string, string) {
	t.Helper()
	requestId, secret := testRandomHex(t, 8), testRandomHex(t, 16)
	body, _ := json.Marshal(map[string]any{
		"request_id": requestId, "secret": secret,
		"hostname": p.hostname, "address": p.address,
		"version": "v1.0", "os": "linux", "arch": "amd64",
	})
	code, out := httpDo(t, httpReq{base: p.base, method: http.MethodPost, path: "/api/agent/apply", body: body})
	if code != http.StatusOK {
		t.Fatalf("提交接入申请应 200，实际 %d: %s", code, out)
	}
	var applied struct {
		Data struct {
			Uuid   string `json:"uuid"`
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(out), &applied)
	if strings.Compare(applied.Data.Uuid, ``) == 0 || strings.Compare(applied.Data.Status, `pending`) != 0 {
		t.Fatalf("申请应返回申请 ID 与待审批状态: %s", out)
	}

	code, out = httpDo(t, httpReq{
		base: p.base, cookie: p.cookie, method: http.MethodPost,
		path: "/api/hostnode/applies/" + applied.Data.Uuid + "/approve",
	})
	if code != http.StatusOK {
		t.Fatalf("审批应 200，实际 %d: %s", code, out)
	}
	var approved struct {
		Data struct {
			Uuid string `json:"uuid"`
			Name string `json:"name"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(out), &approved)
	if strings.Compare(approved.Data.Uuid, ``) == 0 || strings.Compare(approved.Data.Name, p.hostname) != 0 {
		t.Fatalf("审批响应缺少 uuid 或名称不符: %s", out)
	}

	code, out = httpDo(t, httpReq{
		base: p.base, method: http.MethodGet, path: "/api/agent/apply/" + applied.Data.Uuid,
		headers: map[string]string{"X-Apply-Secret": secret},
	})
	if code != http.StatusOK {
		t.Fatalf("领取 API Key 应 200，实际 %d: %s", code, out)
	}
	var state struct {
		Data struct {
			ApiKey   string `json:"api_key"`
			NodeUuid string `json:"node_uuid"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(out), &state)
	if strings.Compare(state.Data.ApiKey, ``) == 0 || strings.Compare(state.Data.NodeUuid, approved.Data.Uuid) != 0 {
		t.Fatalf("应下发与节点 UUID 绑定的 Key: %s", out)
	}
	return approved.Data.Uuid, state.Data.ApiKey
}

// testRandomHex 测试用的随机十六进制串。
func testRandomHex(t *testing.T, n int) string {
	t.Helper()
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("生成随机串失败: %v", err)
	}
	return hex.EncodeToString(buf)
}

// TestHostNodeAPI 主机节点 API 冒烟（申请-审批模型）：
// 未申请时列表为空 → 提交申请 → 幂等 → 拒绝/审批 →
// 列表不带凭据明文 → 探测在线 → 更新不影响 Key → 删除后申请一并失效。
func TestHostNodeAPI(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "hostnode-api.db"))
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
	s := server.New(&config.Config{Server: config.Server{Port: 0}, DB: config.DB{Type: "sqlite"}, Sys: config.Sys{Env: "test"}})
	cookie := proxyLogin(t, s.Engine)

	agent := &fakeAgent{}
	agentSrv := httptest.NewServer(agent)
	t.Cleanup(agentSrv.Close)

	// 初始：没有节点，也没有申请
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/hostnode?page=1&size=10", cookie: cookie, body: nil})
		if !strings.Contains(rec.Body.String(), `"total":0`) {
			t.Fatalf("初始不应有节点: %s", rec.Body.String())
		}
		rec = proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/hostnode/applies?status=pending", cookie: cookie, body: nil})
		if !strings.Contains(rec.Body.String(), `"total":0`) {
			t.Fatalf("初始不应有待审批申请: %s", rec.Body.String())
		}
	}

	// 提交申请：只带本机生成的标识与凭据，此时没有任何身份
	requestId, secret := testRandomHex(t, 8), testRandomHex(t, 16)
	var applyUUID string
	{
		body, _ := json.Marshal(map[string]any{
			"request_id": requestId, "secret": secret,
			"hostname": "node1", "address": agentSrv.URL,
			"version": "v1.0", "os": "linux", "arch": "arm64",
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/agent/apply", body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("提交申请应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Uuid   string `json:"uuid"`
				Status string `json:"status"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		applyUUID = r.Data.Uuid
		if strings.Compare(applyUUID, ``) == 0 || strings.Compare(r.Data.Status, `pending`) != 0 {
			t.Fatalf("申请应返回 ID 与待审批状态: %s", rec.Body.String())
		}
	}

	// 幂等：同一 request_id 重复提交不新建申请
	{
		body, _ := json.Marshal(map[string]any{
			"request_id": requestId, "secret": secret,
			"hostname": "node1", "address": agentSrv.URL,
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/agent/apply", body: body})
		if !strings.Contains(rec.Body.String(), applyUUID) {
			t.Fatalf("重复提交应返回同一张申请: %s", rec.Body.String())
		}
	}

	// 待审批列表：能看到申请，但不含申请凭据摘要
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/hostnode/applies?status=pending", cookie: cookie, body: nil})
		out := rec.Body.String()
		if !strings.Contains(out, applyUUID) || !strings.Contains(out, `"hostname":"node1"`) {
			t.Fatalf("待审批列表应展示申请: %s", out)
		}
		if strings.Contains(out, secret) || strings.Contains(out, `secret_hash`) {
			t.Fatalf("列表不应下发申请凭据: %s", out)
		}
	}

	// 申请凭据不对：401（避免他人抢先领取 Key）
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/agent/apply/" + applyUUID,
			headers: map[string]string{"X-Apply-Secret": strings.Repeat(`f`, 32)}})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("错误申请凭据应 401，实际 %d", rec.Code)
		}
	}

	// 未审批：只有状态，没有 Key
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/agent/apply/" + applyUUID,
			headers: map[string]string{"X-Apply-Secret": secret}})
		if !strings.Contains(rec.Body.String(), `"status":"pending"`) || strings.Contains(rec.Body.String(), `"api_key":"gnk_`) {
			t.Fatalf("未审批不应下发 Key: %s", rec.Body.String())
		}
	}

	// 审批：创建节点（响应不含 Key 明文）
	var nodeUUID string
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/applies/" + applyUUID + "/approve", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("审批应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Uuid string `json:"uuid"`
				Name string `json:"name"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		nodeUUID = r.Data.Uuid
		if strings.Compare(nodeUUID, ``) == 0 || strings.Compare(r.Data.Name, `node1`) != 0 {
			t.Fatalf("审批应创建名为 node1 的节点: %s", rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), `gnk_`) {
			t.Fatalf("审批响应不应包含凭据明文: %s", rec.Body.String())
		}
	}

	// 领取 Key：与节点 UUID 绑定
	var apiKey string
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/agent/apply/" + applyUUID,
			headers: map[string]string{"X-Apply-Secret": secret}})
		if rec.Code != http.StatusOK {
			t.Fatalf("领取应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				ApiKey   string `json:"api_key"`
				NodeUuid string `json:"node_uuid"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		apiKey = r.Data.ApiKey
		if !strings.HasPrefix(apiKey, `gnk_`+nodeUUID+`_`) || strings.Compare(r.Data.NodeUuid, nodeUUID) != 0 {
			t.Fatalf("Key 应内嵌节点 UUID，实际 %q (node=%q)", apiKey, r.Data.NodeUuid)
		}
	}
	agent.setToken(apiKey)

	// 列表：凭据不进响应（仅 has_api_key）
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/hostnode?page=1&size=10", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("列表应 200，实际 %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), apiKey) || strings.Contains(rec.Body.String(), `"api_key"`) {
			t.Fatalf("列表不应下发凭据: %s", rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"has_api_key":true`) {
			t.Fatalf("列表应标记 has_api_key: %s", rec.Body.String())
		}
	}

	// 探测：Key 正确 → online；Key 不对（模拟端拒绝）→ offline
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check", cookie: cookie, body: nil})
		if !strings.Contains(rec.Body.String(), `"status":"online"`) {
			t.Fatalf("探测应 online: %s", rec.Body.String())
		}
		agent.setToken(`gnk_` + nodeUUID + `_deadbeef`)
		rec = proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check", cookie: cookie, body: nil})
		if !strings.Contains(rec.Body.String(), `"status":"offline"`) {
			t.Fatalf("Key 不匹配应 offline: %s", rec.Body.String())
		}
		agent.setToken(apiKey)
	}

	// 更新名称/地址：Key 不受影响（仍能探测在线）
	{
		body, _ := json.Marshal(map[string]any{"name": "node1b", "address": agentSrv.URL})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPut, path: "/api/hostnode/" + nodeUUID, cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("更新应 200，实际 %d", rec.Code)
		}
		rec = proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check", cookie: cookie, body: nil})
		if !strings.Contains(rec.Body.String(), `"status":"online"`) {
			t.Fatalf("更新后探测应在线: %s", rec.Body.String())
		}
	}

	// 删除节点：申请记录一并清理（Key 不可复用的落点）
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodDelete, path: "/api/hostnode/" + nodeUUID, cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("删除应 200，实际 %d", rec.Code)
		}
		rec = proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/agent/apply/" + applyUUID,
			headers: map[string]string{"X-Apply-Secret": secret}})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("删除节点后申请应 404，实际 %d", rec.Code)
		}
	}
}
