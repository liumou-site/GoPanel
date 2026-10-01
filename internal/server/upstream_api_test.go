package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	"cnb.cool/liumou.site/GoPanel/internal/repository/user"
	"cnb.cool/liumou.site/GoPanel/internal/server"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// TestUpstreamAPI 上游业务 API 端到端冒烟：
// 登录 → 创建（含节点）→ 列表/详情 → 更新 → 404 → 未登录 401 → 删除。
func TestUpstreamAPI(t *testing.T) {
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "upstream-api.db")})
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

	// 登录获取会话 cookie（新契约：sm2-key → 加密 → /api/login）
	cookie := proxyLogin(t, s.Engine)

	// 未登录访问应 401
	anonRec := httptest.NewRecorder()
	s.Engine.ServeHTTP(anonRec, httptest.NewRequest(http.MethodGet, "/api/upstream", nil))
	if anonRec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录应 401，实际 %d", anonRec.Code)
	}

	do := func(method, path string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		rec := httptest.NewRecorder()
		s.Engine.ServeHTTP(rec, req)
		return rec
	}

	// 创建上游（含两个节点）
	createBody := []byte(`{"name":"demo","protocol":"http","nodes":[{"address":"127.0.0.1","port":8080},{"address":"127.0.0.1","port":8081}]}`)
	rec := do(http.MethodPost, "/api/upstream", createBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("创建上游应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Data struct {
			ID uint `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Data.ID == 0 {
		t.Fatalf("未返回 id: %s", rec.Body.String())
	}
	id := created.Data.ID

	// 重名冲突
	rec = do(http.MethodPost, "/api/upstream", createBody)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("重名应 400，实际 %d", rec.Code)
	}

	// 列表
	rec = do(http.MethodGet, "/api/upstream?page=1&size=10", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("列表应 200，实际 %d", rec.Code)
	}
	var list struct {
		Data struct {
			List  []map[string]interface{} `json:"list"`
			Total int64                    `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if list.Data.Total != 1 || len(list.Data.List) != 1 {
		t.Fatalf("列表异常: %+v", list.Data)
	}
	if nc := list.Data.List[0]["node_count"]; fmt.Sprint(nc) != "2" {
		t.Fatalf("node_count 应为 2，实际 %v", nc)
	}

	// 详情
	rec = do(http.MethodGet, fmt.Sprintf("/api/upstream/%d", id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("详情应 200，实际 %d", rec.Code)
	}

	// 不存在
	rec = do(http.MethodGet, "/api/upstream/99999", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", rec.Code)
	}

	// 更新（改名 + 单节点）
	updateBody := []byte(`{"name":"demo2","protocol":"http","nodes":[{"address":"10.0.0.2","port":9090}]}`)
	rec = do(http.MethodPut, fmt.Sprintf("/api/upstream/%d", id), updateBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("更新应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, fmt.Sprintf("/api/upstream/%d/nodes?page=1&size=10", id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("节点列表应 200，实际 %d", rec.Code)
	}
	var nodes struct {
		Data struct {
			Total int64 `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &nodes)
	if nodes.Data.Total != 1 {
		t.Fatalf("更新后节点应 1，实际 %d", nodes.Data.Total)
	}

	// 删除
	rec = do(http.MethodDelete, fmt.Sprintf("/api/upstream/%d", id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d", rec.Code)
	}
	rec = do(http.MethodGet, "/api/upstream?page=1&size=10", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if list.Data.Total != 0 {
		t.Fatalf("删除后列表应为空，实际 %d", list.Data.Total)
	}
}

// indexByte 返回 b 在 s 中首次出现的下标，未找到返回 -1。
func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}
