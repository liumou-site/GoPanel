package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/ipwhitelist"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestUpstreamAPI 上游业务 API 端到端冒烟：
// 登录 → 建节点资源 → 创建（绑定节点）→ 列表/详情 → 更新 → 404 →
// 未登录 401 → 删除（节点保留、解除绑定后可删）。
func TestUpstreamAPI(t *testing.T) {
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "upstream-api.db")})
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
	// IP 白名单是全局内存缓存，上一个用例可能写脏：每个 server 显式清空（空名单放行）
	if err := ipwhitelist.SaveEntries([]ipwhitelist.Entry{}); err != nil {
		t.Fatalf("重置白名单失败: %v", err)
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
	uuidOf := func(rec *httptest.ResponseRecorder) string {
		var created struct {
			Data struct {
				Uuid string `json:"uuid"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &created)
		return created.Data.Uuid
	}

	// 创建两个后端节点资源（协议属于节点自身：一个 HTTPS、一个 HTTP）
	nodeA := uuidOf(do(http.MethodPost, "/api/upstream/nodes", []byte(`{"name":"node-a","protocol":"https","address":"127.0.0.1","port":8080}`)))
	nodeB := uuidOf(do(http.MethodPost, "/api/upstream/nodes", []byte(`{"name":"node-b","protocol":"http","address":"127.0.0.1","port":8081}`)))
	if strings.Compare(nodeA, "") == 0 || strings.Compare(nodeB, "") == 0 {
		t.Fatalf("创建节点应返回 uuid")
	}
	// 重名节点应 400
	if rec := do(http.MethodPost, "/api/upstream/nodes", []byte(`{"name":"node-a","address":"127.0.0.2","port":80}`)); rec.Code != http.StatusBadRequest {
		t.Fatalf("重名节点应 400，实际 %d", rec.Code)
	}

	// 创建上游（绑定两个节点）
	createBody := []byte(fmt.Sprintf(`{"name":"demo","load_balance":"ip_hash","bindings":[{"node_uuid":"%s","weight":1},{"node_uuid":"%s","weight":2}]}`, nodeA, nodeB))
	rec := do(http.MethodPost, "/api/upstream", createBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("创建上游应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	id := uuidOf(rec)
	if strings.Compare(id, "") == 0 {
		t.Fatalf("未返回 uuid: %s", rec.Body.String())
	}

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
			List  []map[string]interface{} `json:"items"`
			Total int64                    `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if list.Data.Total != 1 || len(list.Data.List) != 1 {
		t.Fatalf("列表异常: %+v", list.Data)
	}
	if nc := list.Data.List[0]["node_count"]; strings.Compare(fmt.Sprint(nc), "2") != 0 {
		t.Fatalf("node_count 应为 2，实际 %v", nc)
	}
	if lb := list.Data.List[0]["load_balance"]; strings.Compare(fmt.Sprint(lb), "ip_hash") != 0 {
		t.Fatalf("load_balance 应为 ip_hash，实际 %v", lb)
	}

	// 详情（含绑定节点视图）
	rec = do(http.MethodGet, fmt.Sprintf("/api/upstream/%s", id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("详情应 200，实际 %d", rec.Code)
	}
	var detail struct {
		Data struct {
			Nodes []map[string]any `json:"nodes"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	if len(detail.Data.Nodes) != 2 {
		t.Fatalf("详情应含 2 个绑定节点: %+v", detail.Data)
	}
	protocols := map[string]bool{}
	for _, node := range detail.Data.Nodes {
		protocols[fmt.Sprint(node["protocol"])] = true
	}
	if !protocols["http"] || !protocols["https"] {
		t.Fatalf("详情节点协议应包含 http/https: %+v", detail.Data.Nodes)
	}

	// 不存在
	rec = do(http.MethodGet, "/api/upstream/0192d3e4-0000-7000-8000-000000000099", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", rec.Code)
	}

	// 更新（改名 + 单节点绑定）
	updateBody := []byte(fmt.Sprintf(`{"name":"demo2","bindings":[{"node_uuid":"%s","weight":1}]}`, nodeB))
	rec = do(http.MethodPut, fmt.Sprintf("/api/upstream/%s", id), updateBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("更新应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// 节点资源列表（全局）
	rec = do(http.MethodGet, "/api/upstream/nodes?page=1&size=10", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("节点列表应 200，实际 %d", rec.Code)
	}
	var nodes struct {
		Data struct {
			Total int64 `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &nodes)
	if nodes.Data.Total != 2 {
		t.Fatalf("节点资源应 2，实际 %d", nodes.Data.Total)
	}

	// 删除
	rec = do(http.MethodDelete, fmt.Sprintf("/api/upstream/%s", id), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("删除应 200，实际 %d", rec.Code)
	}
	rec = do(http.MethodGet, "/api/upstream?page=1&size=10", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if list.Data.Total != 0 {
		t.Fatalf("删除后列表应为空，实际 %d", list.Data.Total)
	}

	// 上游已删 → 绑定解除，节点可删除
	rec = do(http.MethodDelete, fmt.Sprintf("/api/upstream/nodes/%s", nodeA), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("解绑后删节点应 200，实际 %d: %s", rec.Code, rec.Body.String())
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
