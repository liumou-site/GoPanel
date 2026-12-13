package server_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/service/ssl"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestCertificateAPI 证书 API 冒烟：
// 登录 → 签发私有 CA 证书 → 重名 400 → 列表/详情 → 被代理引用后删除 400 → 更新 → 删除 → CA 下载。
func TestCertificateAPI(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "cert-api.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(operationlog.Reset)
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
		ssl.ResetCA()
		_ = os.RemoveAll(filepath.Join("data", "ssl"))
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

	var certID string
	{
		body, _ := json.Marshal(map[string]any{
			"name": "cert1", "domains": []string{"panel.example.com"}, "key_type": "2048",
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/certificate", cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("签发应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var r struct {
			Data struct {
				Uuid string `json:"uuid"`
				Name string `json:"name"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		certID = r.Data.Uuid
		if strings.Compare(r.Data.Name, "cert1") != 0 {
			t.Fatalf("证书名称不符: %+v", r.Data)
		}
	}

	// 重名冲突
	{
		body, _ := json.Marshal(map[string]any{"name": "cert1", "domains": []string{"x.example.com"}})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/certificate", cookie: cookie, body: body})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("重名应 400，实际 %d", rec.Code)
		}
	}

	// 列表与详情
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/certificate?page=1&size=10", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("列表应 200，实际 %d", rec.Code)
		}
		var r struct {
			Data struct {
				Total int `json:"total"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		if r.Data.Total != 1 {
			t.Fatalf("列表应 1 条，实际 %d", r.Data.Total)
		}
	}

	// 概览
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/certificate/status", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("概览应 200，实际 %d", rec.Code)
		}
	}

	// 建上游（反向代理必须绑定上游组，且组内至少一个启用节点）
	var upID string
	{
		nodeBody, _ := json.Marshal(map[string]any{"name": "cert-node", "address": "10.0.0.9", "port": 8088})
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
		upBody, _ := json.Marshal(map[string]any{
			"name": "cert-up", "protocol": "http", "status": "enabled",
			"bindings": []map[string]any{{"node_uuid": node.Data.Uuid, "weight": 1}},
		})
		rec = proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/upstream", cookie: cookie, body: upBody})
		if rec.Code != http.StatusOK {
			t.Fatalf("建上游应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var up struct {
			Data struct {
				Uuid string `json:"uuid"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &up)
		upID = up.Data.Uuid
	}

	// 引用校验：建代理引用该证书 → 删除证书应 400
	var proxyID string
	{
		body, _ := json.Marshal(map[string]any{
			"name": "pxc", "domain": "panel.example.com", "listen_port": 9090,
			"upstream_uuid": upID, "ssl_enabled": "on", "ssl_cert_uuid": certID,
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

		rec = proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodDelete, path: "/api/certificate/" + certID, cookie: cookie, body: nil})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("被引用删除应 400，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 更新（改名）
	{
		body, _ := json.Marshal(map[string]any{
			"name": "cert1b", "domains": []string{"panel.example.com", "www.example.com"},
		})
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPut, path: "/api/certificate/" + certID, cookie: cookie, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("更新应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 续期
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodPost, path: "/api/certificate/" + certID + "/renew", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("续期应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 先删代理再删证书
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodDelete, path: "/api/proxy/" + proxyID, cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("删代理应 200，实际 %d", rec.Code)
		}
		rec = proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodDelete, path: "/api/certificate/" + certID, cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("删证书应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// CA 下载
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/certificate/ca", cookie: cookie, body: nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("CA 下载应 200，实际 %d", rec.Code)
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("CA 下载内容为空")
		}
	}

	// 证书下载（删除后 404）
	{
		rec := proxyDo(&proxyDoParams{t: t, e: s.Engine, method: http.MethodGet, path: "/api/certificate/" + certID + "/download", cookie: cookie, body: nil})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("已删除证书下载应 404，实际 %d", rec.Code)
		}
	}
}
