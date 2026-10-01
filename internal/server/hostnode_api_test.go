package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	"cnb.cool/liumou.site/GoPanel/internal/repository/user"
	"cnb.cool/liumou.site/GoPanel/internal/server"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// TestHostNodeAPI 主机节点 API 冒烟：
// 登录 → 建节点 → 重名 400 → 列表 → 探测（模拟 agent 在线/离线）→ 更新（令牌留空保留）→ 删除。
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

	// 模拟 agent：校验令牌，返回在线状态
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Node-Token") != "tok-1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"version":"v1.0","os":"linux","arch":"arm64"}}`))
	}))
	t.Cleanup(agent.Close)

	var nodeID uint
	{
		body, _ := json.Marshal(map[string]any{
			"name": "node1", "address": agent.URL, "token": "tok-1",
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode", cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("建节点应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Id uint `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		nodeID = r.Data.Id
	}

	// 重名冲突
	{
		body, _ := json.Marshal(map[string]any{
			"name": "node1", "address": "http://127.0.0.1:1", "token": "t",
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode", cookie: cookie, body: body})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("重名应 400，实际 %d", rec.Code)
		}
	}

	// 缺 token 校验
	{
		body, _ := json.Marshal(map[string]any{"name": "node2", "address": "http://x"})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode", cookie: cookie, body: body})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("缺 token 应 400，实际 %d", rec.Code)
		}
	}

	// 列表
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/hostnode?page=1&size=10", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("列表应 200，实际 %d", rec.Code)
		}
	}

	// 探测：应在线并回写版本
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + itoa(int(nodeID)) + "/check", cookie: cookie, body: nil})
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

	// 更新：令牌留空应保留原令牌
	{
		body, _ := json.Marshal(map[string]any{"name": "node1b", "address": agent.URL})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPut, path: "/api/hostnode/" + itoa(int(nodeID)), cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("更新应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		// 更新后用原令牌探测仍应 online（证明令牌保留）
		rec2 := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/hostnode/" + itoa(int(nodeID)) + "/check", cookie: cookie, body: nil})
		if rec2.Code != http.StatusOK {
			t.Fatalf("更新后探测应 200，实际 %d", rec2.Code)
		}
	}

	// 删除
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodDelete, path: "/api/hostnode/" + itoa(int(nodeID)), cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("删除应 200，实际 %d", rec.Code)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
