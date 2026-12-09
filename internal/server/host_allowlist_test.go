// host_allowlist_test.go 访问 URL 白名单中间件集成测试。
package server_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/hostallowlist"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newHostAllowlistServer 建库 + 创始人 + 启用访问白名单（仅 gopanel.xx.com）的 server。
func newHostAllowlistServer(t *testing.T) http.Handler {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "hostallowlist.db")})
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
	if _, err := hostallowlist.Svc.Save(true, []string{`gopanel.xx.com`}); err != nil {
		t.Fatalf("保存访问白名单失败: %v", err)
	}
	t.Cleanup(func() {
		_, _ = hostallowlist.Svc.Save(false, nil)
		hostallowlist.ResetCacheForTest()
	})
	return s.Engine
}

// hostAllowlistReq 带指定 Host 执行请求，返回状态码。
func hostAllowlistReq(t *testing.T, e http.Handler, path, host string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code
}

func TestHostAllowlistMiddleware(t *testing.T) {
	e := newHostAllowlistServer(t)

	cases := []struct {
		name string
		path string
		host string
		want int
	}{
		{`回环地址放行`, `/api/auth/entry`, `127.0.0.1:12395`, http.StatusOK},
		{`localhost 放行`, `/api/auth/entry`, `localhost:12395`, http.StatusOK},
		{`IPv6 回环放行`, `/api/auth/entry`, `[::1]:12395`, http.StatusOK},
		{`白名单域名放行（带端口）`, `/api/auth/entry`, `gopanel.xx.com:12395`, http.StatusOK},
		{`白名单域名大小写不敏感`, `/api/auth/entry`, `GoPanel.XX.Com`, http.StatusOK},
		{`其他 IP 直接访问拒绝`, `/api/auth/entry`, `1.2.3.4:12395`, http.StatusForbidden},
		{`局域网 IP 拒绝`, `/api/auth/entry`, `192.168.1.5`, http.StatusForbidden},
		{`非白名单域名拒绝`, `/api/auth/entry`, `evil.example.com`, http.StatusForbidden},
		{`前端静态页同样拦截`, `/`, `1.2.3.4`, http.StatusForbidden},
		{`healthz 豁免`, `/healthz`, `1.2.3.4`, http.StatusOK},
	}
	for _, tc := range cases {
		got := hostAllowlistReq(t, e, tc.path, tc.host)
		if got != tc.want {
			t.Errorf("%s：Host=%q 请求 %s 返回 %d，want %d", tc.name, tc.host, tc.path, got, tc.want)
		}
	}
}

func TestHostAllowlistDisabledAllowsAll(t *testing.T) {
	e := newHostAllowlistServer(t)
	if _, err := hostallowlist.Svc.Save(false, []string{`gopanel.xx.com`}); err != nil {
		t.Fatalf("关闭白名单失败: %v", err)
	}
	if got := hostAllowlistReq(t, e, `/api/auth/entry`, `1.2.3.4:12395`); got != http.StatusOK {
		t.Errorf("关闭白名单后任意来源应放行，实际 %d", got)
	}
}
