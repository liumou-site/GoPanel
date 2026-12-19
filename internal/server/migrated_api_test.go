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
	bastionsvc "cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liumou178/GoPanel/internal/service/ipwhitelist"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// 迁移域 handler API 冒烟：登录保护 + 各域核心端点可达且响应结构正确。
// 系统级域（firewall/port/sysinfo）在非 Linux 上可能返回错误响应，
// 断言其不 panic 且响应已生成即可。

func newMigratedServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "migrated-api.db"))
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
	// IP 白名单为全局内存缓存，测试间会泄漏：每个 server 显式清空（空名单放行）
	if err := ipwhitelist.SaveEntries([]ipwhitelist.Entry{}); err != nil {
		t.Fatalf("重置白名单失败: %v", err)
	}
	cfg := &config.Config{
		DB:      config.DB{Type: "sqlite", Database: dbPath},
		Sys:     config.Sys{Env: "test"},
		Server:  config.Server{Port: 12395},
		Bastion: config.Bastion{Enabled: true},
	}
	bastionsvc.ConfigureFeature(cfg.Bastion.Enabled, ``)
	s := server.New(cfg)
	return s.Engine, proxyLogin(t, s.Engine)
}

func apiOK(rec *httptest.ResponseRecorder) bool {
	return rec.Code >= 200 && rec.Code < 500 && rec.Body.Len() > 0
}

func TestMigratedAPIAuthRequired(t *testing.T) {
	e, _ := newMigratedServer(t)
	for _, path := range []string{
		"/api/bastion/status", "/api/cors", "/api/login-lock", "/api/operation-log",
		"/api/ip-whitelist", "/api/config-path", "/api/upgrade/about",
	} {
		rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: path, cookie: "", body: nil})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s 未登录应 401，实际 %d", path, rec.Code)
		}
	}
}

func TestBastionAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	// status：安全码默认关闭，直接返回
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/bastion/status", cookie: cookie, body: nil})
	if !apiOK(rec) || rec.Code == http.StatusInternalServerError {
		t.Fatalf("status 异常: %d %s", rec.Code, rec.Body.String())
	}
	// hosts：空列表
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/bastion/hosts", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("hosts 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var r struct {
		Data struct {
			List  []map[string]any `json:"list"`
			Total int64            `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if r.Data.Total != 0 {
		t.Fatalf("初始主机应为 0，实际 %d", r.Data.Total)
	}
	// groups：空分组
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/bastion/groups", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("groups 应 200，实际 %d", rec.Code)
	}
	// security：默认关闭
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/bastion/security", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("security 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBastionAPIDisabledByDefault(t *testing.T) {
	e, cookie := newMigratedServer(t)
	bastionsvc.ConfigureFeature(false, `/etc/gopanel/config.toml`)
	t.Cleanup(func() { bastionsvc.ConfigureFeature(true, ``) })
	// 概览仍可访问，但只返回开关状态与宿主机终端开启指引
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/bastion/status", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("status 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var r struct {
		Data struct {
			Enabled        bool   `json:"enabled"`
			ConfigFile     string `json:"config_file"`
			DisabledReason string `json:"disabled_reason"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("解析 status 失败: %v", err)
	}
	if r.Data.Enabled || !strings.Contains(r.Data.DisabledReason, `宿主机后台终端`) {
		t.Fatalf("status 应返回关闭状态及终端修改指引: %+v", r.Data)
	}
	// 其余接口在关闭状态下统一 403，避免横向连接
	for _, path := range []string{"/api/bastion/hosts", "/api/bastion/groups", "/api/bastion/security", "/api/bastion/terminal?ticket=x"} {
		rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: path, cookie: cookie, body: nil})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s 关闭时应 403，实际 %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestCORSAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/cors", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("index 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	body, _ := json.Marshal(map[string]any{
		"enabled":       true,
		"allow_origins": []string{"https://x.example.com"},
	})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPost, path: "/api/cors", cookie: cookie, body: body})
	if rec.Code != http.StatusOK {
		t.Fatalf("save 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPost, path: "/api/cors/reset", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("reset 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

func TestLoginLockAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/login-lock", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("index 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// unlock 未锁定的 IP：业务上返回 404（该 IP 未被锁定），响应合法且不 panic
	body, _ := json.Marshal(map[string]string{"ip": "10.0.0.1"})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPost, path: "/api/login-lock/unlock", cookie: cookie, body: body})
	if !apiOK(rec) {
		t.Fatalf("unlock 响应异常: %d %s", rec.Code, rec.Body.String())
	}
}

func TestIPWhitelistAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/ip-whitelist", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("index 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// 新增条目：httptest 客户端 IP 为 192.0.2.1，入白名单后 current_ip 可访问
	body, _ := json.Marshal(map[string]string{"ip": "192.0.2.1", "remark": "测试客户端"})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPost, path: "/api/ip-whitelist", cookie: cookie, body: body})
	if rec.Code != http.StatusOK {
		t.Fatalf("add 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// current_ip 回显
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/ip-whitelist/current_ip", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("current_ip 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// 删除后清空（避免全局缓存影响其他测试）
	delBody, _ := json.Marshal(map[string]string{"ip": "192.0.2.1"})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodDelete, path: "/api/ip-whitelist", cookie: cookie, body: delBody})
	if rec.Code != http.StatusOK {
		t.Fatalf("delete 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

func TestConfigPathAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/config-path", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("index 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/config-path/detect", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("detect 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

func TestConfigSyncAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	// 扫描默认路径（Windows 上路径多半不存在，返回错误响应但不 panic）
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/config-sync/scan", cookie: cookie, body: nil})
	if !apiOK(rec) {
		t.Fatalf("scan 响应异常: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSystemDomainAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	// 系统级域：非 Linux 上可能返回错误响应，但不应 panic
	for _, path := range []string{
		"/api/firewall/status", "/api/firewall/backends",
		"/api/port/list",
		"/api/system/overview", "/api/system/environment", "/api/system/metrics",
	} {
		rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: path, cookie: cookie, body: nil})
		if !apiOK(rec) {
			t.Errorf("%s 响应异常: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestUpgradeAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/upgrade/about", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("about 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var r struct {
		Data struct {
			Version string `json:"version"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if strings.Compare(r.Data.Version, "") == 0 {
		t.Fatal("about 应返回版本号")
	}
	// progress：未下载时返回空进度
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/upgrade/progress", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("progress 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

// TestImageMirrorAPISmoke 系统设置「镜像站」读写冒烟：
// 空配置 → 保存带协议与斜杠的镜像池（服务端归一化）→ 读回一致 → 清空。
func TestImageMirrorAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	// 未配置时返回空池（使用自动站点池，拉取不直连）
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/manager/settings/image_mirror", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("index 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	type imageMirrorResp struct {
		Data struct {
			Mirrors []string `json:"mirrors"`
			Custom  bool     `json:"custom"`
		} `json:"data"`
	}
	// 带协议与结尾斜杠的写法要被归一化成「主机[:端口]」
	body, _ := json.Marshal(map[string]any{"mirrors": []string{"https://docker.1ms.run/"}})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPost, path: "/api/manager/settings/image_mirror", cookie: cookie, body: body})
	if rec.Code != http.StatusOK {
		t.Fatalf("save 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var r imageMirrorResp
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil ||
		len(r.Data.Mirrors) != 1 || strings.Compare(r.Data.Mirrors[0], "docker.1ms.run") != 0 || !r.Data.Custom {
		t.Fatalf("保存后应回传归一化镜像池 [docker.1ms.run]，实际 %s (err=%v)", rec.Body.String(), err)
	}
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/manager/settings/image_mirror", cookie: cookie, body: nil})
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil ||
		len(r.Data.Mirrors) != 1 || strings.Compare(r.Data.Mirrors[0], "docker.1ms.run") != 0 {
		t.Fatalf("读回应与保存一致，实际 %s", rec.Body.String())
	}
	// 空数组 = 清空镜像池（拉取直连）
	body, _ = json.Marshal(map[string]any{"mirrors": []string{}})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPost, path: "/api/manager/settings/image_mirror", cookie: cookie, body: body})
	if rec.Code != http.StatusOK {
		t.Fatalf("清空应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if len(r.Data.Mirrors) != 0 || !r.Data.Custom {
		t.Fatalf("清空后应为空池且为手动管理，实际 %s", rec.Body.String())
	}
	// 非法请求体统一拦截为 400
	invalidBodies := []struct {
		name string
		body string
	}{
		{"旧字段 mirror 应被拒绝", `{"mirror":"docker.1ms.run"}`},
		{"auto 与 mirrors 互斥", `{"auto":true,"mirrors":["docker.1ms.run"]}`},
		{"缺少 mirrors", `{"auto":false}`},
		{"非法地址", `{"mirrors":["http://"]}`},
		{"重复站点", `{"mirrors":["docker.1ms.run","https://docker.1ms.run/"]}`},
		{"超过上限", `{"mirrors":["a.example","b.example","c.example","d.example"]}`},
	}
	for _, tc := range invalidBodies {
		rec = proxyDo(&proxyDoParams{
			t: t, e: e, method: http.MethodPost,
			path: "/api/manager/settings/image_mirror", cookie: cookie, body: []byte(tc.body),
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s 应 400，实际 %d: %s", tc.name, rec.Code, rec.Body.String())
		}
	}
}

// TestStoreSettingsAPISmoke 系统设置「商店设置」读写冒烟：
// 默认版本数量 3 → 保存时超上限收敛到 10 → 读回一致。
func TestStoreSettingsAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/manager/settings/store", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("读取商店设置应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Data struct {
			DefaultCreateUpstream    bool `json:"default_create_upstream"`
			DefaultCreateBackendNode bool `json:"default_create_backend_node"`
			DefaultOpenFirewall      bool `json:"default_open_firewall"`
			MaxVersionTags           int  `json:"max_version_tags"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Data.MaxVersionTags != 3 {
		t.Fatalf("默认版本展示数量应为 3，实际 %s (err=%v)", rec.Body.String(), err)
	}

	body, _ := json.Marshal(map[string]any{
		"default_create_upstream":     true,
		"default_create_backend_node": true,
		"default_open_firewall":       false,
		"max_version_tags":            99,
	})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPost, path: "/api/manager/settings/store", cookie: cookie, body: body})
	if rec.Code != http.StatusOK {
		t.Fatalf("保存商店设置应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("解析保存响应失败: %v", err)
	}
	if !result.Data.DefaultCreateUpstream || !result.Data.DefaultCreateBackendNode || result.Data.DefaultOpenFirewall || result.Data.MaxVersionTags != 10 {
		t.Fatalf("保存后配置应归一化，实际 %+v", result.Data)
	}
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/manager/settings/store", cookie: cookie, body: nil})
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	if !result.Data.DefaultCreateUpstream || !result.Data.DefaultCreateBackendNode || result.Data.DefaultOpenFirewall || result.Data.MaxVersionTags != 10 {
		t.Fatalf("读回应与保存一致，实际 %+v", result.Data)
	}
}

// TestOperationLogAPISmoke 操作日志域：登录成功本身会写一条 login 事件，
// 列表应能查到；筛选项元数据固定返回三类分类。
func TestOperationLogAPISmoke(t *testing.T) {
	e, cookie := newMigratedServer(t)
	// 触发一条写操作（cors 保存，载荷为空也能走到成功分支）
	_ = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPost, path: "/api/cors", cookie: cookie, body: nil})

	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/operation-log?size=5", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("列表应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}

	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/operation-log/meta", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "login") {
		t.Fatalf("meta 应含登录分类，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 清理接口不带请求体：按默认保留天数清理，不应报错
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodDelete, path: "/api/operation-log", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("清理应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}
