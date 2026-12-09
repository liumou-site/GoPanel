package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
	"cnb.cool/liumou178/GoPanel/internal/service/ipwhitelist"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// API Key 域 API 冒烟：开关、创建（白名单必填且禁止任意地址）、
// X-API-Key 认证（命中白名单放行、白名单外 401、总开关关闭 401）。

func newApiKeyServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "apikey-api.db"))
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
	if err := seedRestrictedIdentity(); err != nil {
		t.Fatalf("创建受限角色失败: %v", err)
	}
	if err := apikey.SetEnabled(false); err != nil {
		t.Fatalf("初始化 API Key 开关失败: %v", err)
	}
	if err := ipwhitelist.SaveEntries([]ipwhitelist.Entry{}); err != nil {
		t.Fatalf("重置白名单失败: %v", err)
	}
	cfg := &config.Config{
		DB:     config.DB{Type: "sqlite", Database: dbPath},
		Sys:    config.Sys{Env: "test"},
		Server: config.Server{Port: 12395},
	}
	s := server.New(cfg)
	return s.Engine, proxyLogin(t, s.Engine)
}

// apiKeyPostParams 请求参数（封装以满足函数参数个数规范）。
type apiKeyPostParams struct {
	cookie   string // 登录会话 Cookie
	method   string // HTTP 方法
	path     string // 请求路径
	body     string // 请求体（空串表示无 body）
	remoteIP string // 客户端来源 IP（空串使用默认）
}

// apiKeyPost 以登录会话调用 API Key 管理接口并解析标准信封。
func apiKeyPost(t *testing.T, e http.Handler, p apiKeyPostParams) (int, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if strings.Compare(p.body, "") == 0 {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(p.body)
	}
	req := httptest.NewRequest(p.method, p.path, reader)
	withEntrance(req)
	if strings.Compare(p.body, "") != 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.Compare(p.cookie, "") != 0 {
		req.Header.Set("Cookie", p.cookie)
	}
	if strings.Compare(p.remoteIP, "") != 0 {
		req.RemoteAddr = p.remoteIP
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestApiKeyFlow(t *testing.T) {
	e, cookie := newApiKeyServer(t)

	// 未开启前：X-API-Key 一律 401
	req := httptest.NewRequest(http.MethodGet, `/api/user/info`, nil)
	withEntrance(req)
	req.Header.Set(`X-API-Key`, `gpk_any`)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未开启开关时 X-API-Key 应 401，得到 %d", rec.Code)
	}

	// 开启总开关
	if code, _ := apiKeyPost(t, e, apiKeyPostParams{cookie: cookie, method: http.MethodPost, path: `/api/manager/apikey/enabled`, body: `{"enabled":true}`}); code != http.StatusOK {
		t.Fatalf("开启开关失败: %d", code)
	}

	// 白名单为空：拒绝创建
	if code, body := apiKeyPost(t, e, apiKeyPostParams{cookie: cookie, method: http.MethodPost, path: `/api/manager/apikey`, body: `{"name":"test","whitelist":[]}`}); code != http.StatusBadRequest {
		t.Fatalf("空白名单应 400，得到 %d %v", code, body)
	}

	// 0.0.0.0/0：拒绝创建（不允许设置全部）
	if code, _ := apiKeyPost(t, e, apiKeyPostParams{cookie: cookie, method: http.MethodPost, path: `/api/manager/apikey`, body: `{"name":"test","whitelist":["0.0.0.0/0"]}`}); code != http.StatusBadRequest {
		t.Fatalf("0.0.0.0/0 应 400")
	}

	// 合法创建：httptest 默认客户端 IP 为 192.0.2.1
	code, body := apiKeyPost(t, e, apiKeyPostParams{cookie: cookie, method: http.MethodPost, path: `/api/manager/apikey`, body: `{"name":"脚本","whitelist":["192.0.2.1"],"permissions":[{"resource":"dashboard","actions":["read"]}]}`})
	if code != http.StatusOK {
		t.Fatalf("创建失败: %d %v", code, body)
	}
	raw, _ := json.Marshal(body["data"])
	var created struct {
		Key string `json:"key"`
		ID  string `json:"id"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || !strings.HasPrefix(created.Key, "gpk_") {
		t.Fatalf("创建响应缺少 gpk_ 密钥: %s (%v)", raw, err)
	}

	// 白名单内来源：Key 只能访问授权业务域
	req = httptest.NewRequest(http.MethodGet, `/api/dashboard/summary`, nil)
	withEntrance(req)
	req.Header.Set(`X-API-Key`, created.Key)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("白名单内 X-API-Key 访问 dashboard 应放行，得到 %d %s", rec.Code, rec.Body.String())
	}

	// 用户信息永远不对 API Key 开放（即使创建人是管理员）
	req = httptest.NewRequest(http.MethodGet, `/api/user/info`, nil)
	withEntrance(req)
	req.Header.Set(`X-API-Key`, created.Key)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("API Key 访问 /user/info 应 403，得到 %d %s", rec.Code, rec.Body.String())
	}

	// 系统设置同样不对 API Key 开放
	req = httptest.NewRequest(http.MethodGet, `/api/manager/settings/access`, nil)
	withEntrance(req)
	req.Header.Set(`X-API-Key`, created.Key)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("API Key 访问 /manager/settings 应 403，得到 %d", rec.Code)
	}

	// 白名单外来源：401
	req = httptest.NewRequest(http.MethodGet, `/api/dashboard/summary`, nil)
	withEntrance(req)
	req.Header.Set(`X-API-Key`, created.Key)
	req.RemoteAddr = `10.9.9.9:5555`
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("白名单外来源应 401，得到 %d", rec.Code)
	}

	// 关闭总开关：全部 Key 失效
	if code, _ := apiKeyPost(t, e, apiKeyPostParams{cookie: cookie, method: http.MethodPost, path: `/api/manager/apikey/enabled`, body: `{"enabled":false}`}); code != http.StatusOK {
		t.Fatalf("关闭开关失败: %d", code)
	}
	req = httptest.NewRequest(http.MethodGet, `/api/dashboard/summary`, nil)
	withEntrance(req)
	req.Header.Set(`X-API-Key`, created.Key)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("总开关关闭后应 401，得到 %d", rec.Code)
	}

	// 删除 Key
	if code, _ := apiKeyPost(t, e, apiKeyPostParams{cookie: cookie, method: http.MethodDelete, path: `/api/manager/apikey/` + created.ID}); code != http.StatusOK {
		t.Fatalf("删除 Key 失败: %d", code)
	}
}
