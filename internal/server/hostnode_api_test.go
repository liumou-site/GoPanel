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
// 只认当前令牌（令牌由被测主节点签发，测试在创建节点后回填）。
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

// TestHostNodeAPI 主机节点 API 冒烟：
// 登录 → 建节点（主节点签发令牌）→ 重名 400 → 缺字段 400 → 列表 →
// 探测（在线）→ 重置令牌（旧令牌立即失效）→ 更新（不影响令牌）→ 删除。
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

	// 建节点：令牌由主节点签发，随响应一次性返回
	var nodeUUID, nodeToken string
	{
		body, _ := json.Marshal(map[string]any{
			"name": "node1", "address": agentSrv.URL,
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode", cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("建节点应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Uuid  string `json:"uuid"`
				Token string `json:"token"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		nodeUUID, nodeToken = r.Data.Uuid, r.Data.Token
		if nodeUUID == "" {
			t.Fatalf("建节点未返回 uuid: %s", rec.Body.String())
		}
		if len(nodeToken) != 64 {
			t.Fatalf("节点令牌应为 64 位十六进制，实际 %d 位: %q", len(nodeToken), nodeToken)
		}
	}
	agent.setToken(nodeToken)

	// 重名冲突
	{
		body, _ := json.Marshal(map[string]any{"name": "node1", "address": "http://127.0.0.1:1"})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode", cookie: cookie, body: body})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("重名应 400，实际 %d", rec.Code)
		}
	}

	// 缺名称校验
	{
		body, _ := json.Marshal(map[string]any{"address": "http://x"})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode", cookie: cookie, body: body})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("缺名称应 400，实际 %d", rec.Code)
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
			t.Fatalf("更新应 200，实际 %d: %s", rec.Code, rec.Body.String())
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
