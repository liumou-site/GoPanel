package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/user"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/server"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// fakeAgent 模拟一台子节点的 /api/agent/* 端点：
// 只认当前令牌（令牌由被测主节点签发，测试在节点注册后回填）。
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

func (f *fakeAgent) tokenHits() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits
}

func (f *fakeAgent) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	expected := f.token
	f.mu.Unlock()
	if expected == "" || r.Header.Get("X-Node-Token") != expected {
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

// issueNodeParams 签发 + 注册一步到位的参数（封装成结构体以符合参数个数门禁）。
type issueNodeParams struct {
	base     string // 主节点地址（httptest）
	cookie   string // 主节点登录会话
	address  string // 节点自报的可访问地址
	hostname string // 节点自报的主机名
}

// issueAndRegisterNode 走完整注册链路：主节点签发注册命令（不建节点）→
// 节点持令牌经 /api/agent/register 自报身份完成注册。
// 返回节点 uuid 与令牌明文——模拟「节点自己把自己注册进主节点」。
func issueAndRegisterNode(t *testing.T, p issueNodeParams) (string, string) {
	t.Helper()
	code, out := httpDo(t, httpReq{base: p.base, cookie: p.cookie, method: http.MethodPost, path: "/api/hostnode/command", body: []byte(`{}`)})
	if code != http.StatusOK {
		t.Fatalf("签发注册命令应 200，实际 %d: %s", code, out)
	}
	var issued struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(out), &issued)
	if len(issued.Data.Token) != 64 {
		t.Fatalf("注册令牌应为 64 位十六进制，实际 %q", issued.Data.Token)
	}
	body, _ := json.Marshal(map[string]any{
		"hostname": p.hostname, "address": p.address,
		"version": "v1.0", "os": "linux", "arch": "amd64",
	})
	code, out = httpDo(t, httpReq{
		base: p.base, cookie: "", method: http.MethodPost, path: "/api/agent/register",
		headers: map[string]string{"X-Node-Token": issued.Data.Token}, body: body,
	})
	if code != http.StatusOK {
		t.Fatalf("节点注册应 200，实际 %d: %s", code, out)
	}
	var registered struct {
		Data struct {
			Uuid string `json:"uuid"`
			Name string `json:"name"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(out), &registered)
	if registered.Data.Uuid == `` || registered.Data.Name != p.hostname {
		t.Fatalf("注册响应缺少 uuid 或名称不符: %s", out)
	}
	return registered.Data.Uuid, issued.Data.Token
}

// TestHostNodeAPI 主机节点 API 冒烟：
// 签发注册命令（不建节点）→ 节点自助注册（重复执行同一条命令不新建号）→
// 未知令牌注册 401 → 列表（令牌不进响应）→ 探测（在线）→
// 重置令牌（旧命令失效、新令牌可重注册）→ 更新（不影响令牌）→ 删除。
func TestHostNodeAPI(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "hostnode-api.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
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

	// 签发注册命令：只返回令牌明文，不创建任何节点
	var nodeToken string
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/command", cookie: cookie, body: []byte(`{}`)})
		if rec.Code != http.StatusOK {
			t.Fatalf("签发注册命令应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Token string `json:"token"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		nodeToken = r.Data.Token
		if len(nodeToken) != 64 {
			t.Fatalf("注册令牌应为 64 位十六进制，实际 %d 位: %q", len(nodeToken), nodeToken)
		}
	}
	// 签发后列表仍为空：命令没被执行之前，主节点侧看不到任何节点
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/hostnode?page=1&size=10", cookie: cookie, body: nil})
		if !strings.Contains(rec.Body.String(), `"total":0`) {
			t.Fatalf("签发注册命令不应产生节点: %s", rec.Body.String())
		}
	}

	// 未知令牌注册：401（主节点无法被凭空添加）
	{
		body, _ := json.Marshal(map[string]any{"hostname": "intruder", "address": "http://10.0.0.9:12395"})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/agent/register", body: body,
			headers: map[string]string{"X-Node-Token": strings.Repeat(`a`, 64)}})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("未知令牌注册应 401，实际 %d", rec.Code)
		}
	}

	// 节点自助注册：自报身份，主节点据此创建节点记录
	var nodeUUID string
	{
		body, _ := json.Marshal(map[string]any{
			"hostname": "node1", "address": agentSrv.URL,
			"version": "v1.0", "os": "linux", "arch": "arm64",
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/agent/register", body: body,
			headers: map[string]string{"X-Node-Token": nodeToken}})
		if rec.Code != http.StatusOK {
			t.Fatalf("节点注册应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Uuid string `json:"uuid"`
				Name string `json:"name"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		nodeUUID = r.Data.Uuid
		if nodeUUID == "" || r.Data.Name != "node1" {
			t.Fatalf("注册响应缺少 uuid 或名称应为 node1: %s", rec.Body.String())
		}
	}
	agent.setToken(nodeToken)

	// 同一枚命令重复执行：刷新同一节点，不新建号
	{
		body, _ := json.Marshal(map[string]any{"hostname": "node1", "address": agentSrv.URL})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/agent/register", body: body,
			headers: map[string]string{"X-Node-Token": nodeToken}})
		if rec.Code != http.StatusOK {
			t.Fatalf("重复注册应 200，实际 %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), nodeUUID) {
			t.Fatalf("重复注册应返回同一节点: %s", rec.Body.String())
		}
	}

	// 列表：令牌不进响应（仅 has_token）
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/hostnode?page=1&size=10", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("列表应 200，实际 %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), nodeToken) {
			t.Fatalf("列表不应下发令牌明文: %s", rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"has_token":true`) {
			t.Fatalf("列表应标记 has_token: %s", rec.Body.String())
		}
	}

	// 探测：令牌正确 → online
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("探测应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Status string `json:"status"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		if r.Data.Status != "online" {
			t.Fatalf("探测应 online，实际 %s", r.Data.Status)
		}
	}

	// 重置令牌：返回新明文，且必须与旧令牌不同
	var newToken string
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/token", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("重置令牌应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Token string `json:"token"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		newToken = r.Data.Token
		if len(newToken) != 64 || newToken == nodeToken {
			t.Fatalf("重置后应得到不同的新令牌，实际 %q", newToken)
		}
	}

	// 旧命令彻底失效：同一枚令牌再注册 → 401
	{
		body, _ := json.Marshal(map[string]any{"hostname": "node1", "address": agentSrv.URL})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/agent/register", body: body,
			headers: map[string]string{"X-Node-Token": nodeToken}})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("旧命令在重置后应失效（401），实际 %d", rec.Code)
		}
	}

	// 旧令牌已失效：模拟端仍认旧令牌，节点侧会拒绝 → 状态回退 offline
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check", cookie: cookie, body: nil})
		var r struct {
			Data struct {
				Status string `json:"status"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		if r.Data.Status != "offline" {
			t.Fatalf("旧令牌应失效（探测 offline），实际 %s", r.Data.Status)
		}
	}

	// 换成新令牌 → 恢复 online
	agent.setToken(newToken)
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check", cookie: cookie, body: nil})
		var r struct {
			Data struct {
				Status string `json:"status"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		if r.Data.Status != "online" {
			t.Fatalf("新令牌应可用（探测 online），实际 %s", r.Data.Status)
		}
	}

	// 更新名称/地址：令牌不受影响（仍能探测在线）
	{
		body, _ := json.Marshal(map[string]any{"name": "node1b", "address": agentSrv.URL})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPut, path: "/api/hostnode/" + nodeUUID, cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("更新应 200，实际 %d", rec.Code)
		}
		rec2 := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + nodeUUID + "/check", cookie: cookie, body: nil})
		if rec2.Code != http.StatusOK {
			t.Fatalf("更新后探测应 200，实际 %d", rec2.Code)
		}
	}

	// 删除
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodDelete, path: "/api/hostnode/" + nodeUUID, cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("删除应 200，实际 %d", rec.Code)
		}
	}
}
