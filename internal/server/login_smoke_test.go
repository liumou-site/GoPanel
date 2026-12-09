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
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestLoginHTTP 登录链路进程内冒烟：
// 建库 → 建创始人 → /api/auth/captcha → /api/login 成功/失败。
func TestLoginHTTP(t *testing.T) {
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "smoke.db")})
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
		Server: config.Server{Port: 0},
		DB:     config.DB{Type: "sqlite"},
		Sys:    config.Sys{Env: "test"},
	}
	s := server.New(cfg)

	// 健康检查
	rec := httptest.NewRecorder()
	s.Engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz 应 200，实际 %d", rec.Code)
	}

	// 验证码（标准信封：{code, message, data:{captchaID, ...}}）
	rec = httptest.NewRecorder()
	captchaReq := httptest.NewRequest(http.MethodGet, "/api/auth/captcha", nil)
	withEntrance(captchaReq)
	s.Engine.ServeHTTP(rec, captchaReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("captcha 应 200，实际 %d", rec.Code)
	}
	var capResp struct {
		Code int `json:"code"`
		Data struct {
			CaptchaID string `json:"captchaID"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &capResp); err != nil || capResp.Code != 200 || strings.Compare(capResp.Data.CaptchaID, "") == 0 {
		t.Fatalf("captcha 返回结构异常: %s", rec.Body.String())
	}

	// 正确密码（新契约：SM2 密文登录，返回 token + 会话 cookie）
	if cookie, token := newLoginSession(t, s.Engine, "admin", "admin123"); strings.Compare(cookie, "") == 0 || strings.Compare(token, "") == 0 {
		t.Fatalf("正确密码登录应返回 cookie 与 token")
	}
	// 错误密码
	if rec := tryLogin(t, s.Engine, "admin", "bad"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("错误密码登录应 401，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// 不存在用户
	if rec := tryLogin(t, s.Engine, "nobody", "x"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("不存在用户登录应 401，实际 %d", rec.Code)
	}
	// 参数缺失
	rec = httptest.NewRecorder()
	missingReq := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader([]byte(`{}`)))
	withEntrance(missingReq)
	s.Engine.ServeHTTP(rec, missingReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺参数应 400，实际 %d", rec.Code)
	}
	// 验证码分流：答案不符 → 「验证码错误」；同一 ID 再提交 → 「已失效」。
	// 升级/重启会清空进程内存里的答案，第二种文案才是用户能自救的那句。
	{
		prefix := loginAttempt{User: "admin", Pass: "admin123", CaptchaID: capResp.Data.CaptchaID, Code: "abcdef"}
		bad := tryLoginWithCaptcha(t, s.Engine, prefix)
		if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "验证码错误") {
			t.Fatalf("验证码答案错误应 400 且提示「验证码错误」，实际 %d: %s", bad.Code, bad.Body.String())
		}
		again := tryLoginWithCaptcha(t, s.Engine, prefix)
		if again.Code != http.StatusBadRequest || !strings.Contains(again.Body.String(), "失效") {
			t.Fatalf("已消费的验证码 ID 应提示「已失效」，实际 %d: %s", again.Code, again.Body.String())
		}
	}
}
