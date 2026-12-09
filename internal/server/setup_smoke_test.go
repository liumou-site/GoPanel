package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestSetupThenLogin 安装向导 → 登录 端到端冒烟：
// 未安装 → 创建管理员 → 已安装 → 登录成功/失败。
func TestSetupThenLogin(t *testing.T) {
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "setup-smoke.db")})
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
	s := server.New(&config.Config{Server: config.Server{Port: 0}, DB: config.DB{Type: "sqlite"}, Sys: config.Sys{Env: "test"}})

	getState := func() (bool, int) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/setup/state", nil)
		withEntrance(req)
		s.Engine.ServeHTTP(rec, req)
		// 统一响应信封：安装状态在 data 段（{code,message,data:{installed}}）
		var body struct {
			Data struct {
				Installed bool `json:"installed"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return body.Data.Installed, rec.Code
	}

	// 初始未安装
	if installed, code := getState(); code != http.StatusOK || installed {
		t.Fatalf("初始应未安装: installed=%v code=%d", installed, code)
	}

	// 创建管理员（对齐新前端 SetupAdminParams：admin_user/admin_pass）
	// 路由必须在 /api 下（ISSUE #161）：前端 client.ts 的 baseURL 为 /api
	body, _ := json.Marshal(map[string]string{"admin_user": "admin", "admin_pass": "admin123"})
	rec := httptest.NewRecorder()
	adminReq := httptest.NewRequest(http.MethodPost, "/api/setup/admin", bytes.NewReader(body))
	withEntrance(adminReq)
	s.Engine.ServeHTTP(rec, adminReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("创建管理员应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 已安装
	if installed, code := getState(); code != http.StatusOK || !installed {
		t.Fatalf("创建后应已安装: installed=%v code=%d", installed, code)
	}

	// 弱密码被拒
	body, _ = json.Marshal(map[string]string{"admin_user": "admin2", "admin_pass": "weak"})
	rec = httptest.NewRecorder()
	weakReq := httptest.NewRequest(http.MethodPost, "/api/setup/admin", bytes.NewReader(body))
	withEntrance(weakReq)
	s.Engine.ServeHTTP(rec, weakReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("弱密码应 400，实际 %d", rec.Code)
	}

	// 登录成功（新契约：SM2 密文）
	if cookie, token := newLoginSession(t, s.Engine, "admin", "admin123"); strings.Compare(cookie, "") == 0 || strings.Compare(token, "") == 0 {
		t.Fatalf("安装后登录应返回 cookie 与 token")
	}
}
