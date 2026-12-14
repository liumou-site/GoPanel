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
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	"cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestProxyAPI 反向代理 API 冒烟：
// 登录 → 建上游 → 建代理（绑定）→ 端点冲突 → 列表带 dial → 详情带上游视图 → 更新 → 删除。
func TestProxyAPI(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "proxy-api.db"))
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
	cfg := &config.Config{
		DB:     config.DB{Type: "sqlite", Database: dbPath},
		Sys:    config.Sys{Env: "test"},
		Server: config.Server{Port: 12395},
	}
	s := server.New(cfg)

	cookie := proxyLogin(t, s.Engine)

	// 未绑定上游的反向代理必须被拒绝（负载均衡与节点职责已归上游组）
	{
		body, _ := json.Marshal(map[string]any{
			"name": "px-no-upstream", "domain": "no-upstream.example.com", "listen_port": 8082,
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/proxy", cookie: cookie, body: body})
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "SITE.UPSTREAM.REQUIRED") {
			t.Fatalf("未绑定上游应 400 SITE.UPSTREAM.REQUIRED，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 建后端节点资源 + 上游（绑定该节点，用于验证 dial 汇总）
	var upID string
	{
		nodeBody, _ := json.Marshal(map[string]any{"name": "node-up1", "address": "10.0.0.1", "port": 8088})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/upstream/nodes", cookie: cookie, body: nodeBody})
		if rec.Code != http.StatusOK {
			t.Fatalf("建节点应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var node struct {
			Data struct {
				Uuid string `json:"uuid"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &node)
		if strings.Compare(node.Data.Uuid, "") == 0 {
			t.Fatalf("建节点未返回 uuid: %s", rec.Body.String())
		}
		body, _ := json.Marshal(map[string]any{
			"name": "up1", "protocol": "http", "status": "enabled",
			"bindings": []map[string]any{{"node_uuid": node.Data.Uuid, "weight": 1}},
		})
		rec = proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/upstream", cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("建上游应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Uuid string `json:"uuid"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		upID = r.Data.Uuid
	}

	// 建代理
	var proxyID string
	{
		body, _ := json.Marshal(map[string]any{
			"name": "px1", "domain": "a.example.com", "listen_port": 8080,
			"upstream_uuid": upID,
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/proxy", cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("建代理应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Uuid string `json:"uuid"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		proxyID = r.Data.Uuid
	}

	// 同端点冲突（同域名同端口）
	{
		body, _ := json.Marshal(map[string]any{
			"name": "px2", "domain": "a.example.com", "listen_port": 8080,
			"upstream_uuid": upID,
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/proxy", cookie: cookie, body: body})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("端点冲突应 400，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 同名称冲突
	{
		body, _ := json.Marshal(map[string]any{
			"name": "px1", "domain": "b.example.com", "listen_port": 8081,
			"upstream_uuid": upID,
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/proxy", cookie: cookie, body: body})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("名称冲突应 400，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 列表带绑定上游与 dial
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/proxy?page=1&size=10", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("列表应 200，实际 %d", rec.Code)
		}
		var r struct {
			Data struct {
				Total int64 `json:"total"`
				Rows  []struct {
					Name         string `json:"name"`
					UpstreamUuid string `json:"upstream_uuid"`
					Dial         string `json:"dial"`
				} `json:"items"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		total, rowCount := r.Data.Total, len(r.Data.Rows)
		var upUuid, dial string
		if rowCount > 0 {
			upUuid, dial = r.Data.Rows[0].UpstreamUuid, r.Data.Rows[0].Dial
		}
		if total != 1 || rowCount != 1 || strings.Compare(upUuid, upID) != 0 {
			t.Fatalf("列表应 1 条且直挂上游，实际 total=%d rows=%d up=%q body=%s",
				total, rowCount, upUuid, rec.Body.String())
		}
		if strings.Compare(dial, "") == 0 {
			t.Fatalf("列表 dial 不应为空")
		}
	}

	// 详情带上游视图
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: fmt.Sprintf("/api/proxy/%s", proxyID), cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("详情应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Upstream *struct {
					Uuid string `json:"uuid"`
					Name string `json:"name"`
				} `json:"upstream"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		if r.Data.Upstream == nil || strings.Compare(r.Data.Upstream.Name, "up1") != 0 {
			t.Fatalf("详情上游视图应为 up1，实际 %+v", r.Data.Upstream)
		}
	}

	// 更新代理（改名 + 直挂上游）
	{
		body, _ := json.Marshal(map[string]any{
			"name": "px1b", "domain": "a.example.com", "listen_port": 8080,
			"upstream_uuid": upID,
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPut, path: fmt.Sprintf("/api/proxy/%s", proxyID), cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("更新应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 删除
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodDelete, path: fmt.Sprintf("/api/proxy/%s", proxyID), cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("删除应 200，实际 %d", rec.Code)
		}
	}
}

func proxyLogin(t *testing.T, e http.Handler) string {
	t.Helper()
	// 业务接口测试不走安全入口：safeentry 是包级单例，内存缓存跨用例残留，
	// 叠加每个用例换临时 DB 与 1s 缓存 TTL，Path() 会在登录写 Cookie 与
	// 后续请求校验之间漂移，EntranceGuard 据此误判 401。
	// 安全入口本身的拦截语义由 entrance_guard_test.go 单独覆盖。
	_, _ = safeentry.SafeEntry.SetEnabled(false)
	safeentry.ResetSafeEntryCacheForTest()
	cookie, _ := newLoginSession(t, e, "admin", "admin123")
	return cookie
}

// proxyDoParams proxyDo 请求参数。
type proxyDoParams struct {
	// t 测试实例（用于 t.Helper 与失败断言）
	t *testing.T
	// e 被测 HTTP 处理器
	e http.Handler
	// method 请求方法（GET/POST/PUT/DELETE）
	method string
	// path 请求路径（含查询串）
	path string
	// cookie 登录会话 Cookie
	cookie string
	// body 请求体（nil 表示无 body）
	body []byte
	// headers 额外请求头（如节点注册链路的 X-Node-Token）
	headers map[string]string
}

func proxyDo(params *proxyDoParams) *httptest.ResponseRecorder {
	params.t.Helper()
	var reader *bytes.Reader
	if params.body != nil {
		reader = bytes.NewReader(params.body)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(params.method, params.path, reader)
	req.Header.Set("Cookie", params.cookie)
	for key, value := range params.headers {
		req.Header.Set(key, value)
	}
	if params.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	params.e.ServeHTTP(rec, req)
	return rec
}
