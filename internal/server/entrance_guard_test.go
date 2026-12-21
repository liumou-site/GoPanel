package server_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"

	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/mojocn/base64Captcha"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	"cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newEntranceServer 建库 + 创始人 + 启用安全入口的 server。
// 返回 engine 与启用后的随机入口路径。
func newEntranceServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "entrance.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	t.Cleanup(operationlog.Reset)

	// 先迁移再切默认库：上一个用例遗留的后台协程可能在迁移窗口内查询
	// gopanel_user，提前 SetDefault 会让它读到尚未建表的库，CI 上表现为
	// 登录接口 401「用户名或密码错误」（实际是 no such table）。
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	store.SetDefault(db)
	settings.ResetStoreSettingsCacheForTest()
	if err := user.New().CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}
	s := server.New(&config.Config{Server: config.Server{Port: 0}, DB: config.DB{Type: "sqlite"}, Sys: config.Sys{Env: "test"}})

	info, err := safeentry.SafeEntry.SetEnabled(true)
	if err != nil {
		t.Fatalf("启用安全入口失败: %v", err)
	}
	t.Cleanup(func() {
		_, _ = safeentry.SafeEntry.SetEnabled(false)
		safeentry.ResetSafeEntryCacheForTest()
	})
	if strings.Compare(info.Path, "") == 0 {
		t.Fatalf("启用后应有随机路径")
	}
	return s.Engine, info.Path
}

// entranceHeader 构造 EntranceCode 头值（base64）。
func entranceHeader(entrance string) string {
	return base64.StdEncoding.EncodeToString([]byte(entrance))
}

// doReqParams 带可选 Cookie 与 EntranceCode 头执行请求的参数。
type doReqParams struct {
	// e 被测 HTTP 处理器
	e http.Handler
	// method 请求方法
	method string
	// path 请求路径
	path string
	// entrance 安全入口随机路径（空串表示不带 EntranceCode 头）
	entrance string
	// cookie 会话 Cookie（空串表示不带 Cookie）
	cookie string
}

// doReq 带可选 Cookie 与 EntranceCode 头执行请求。
func doReq(p doReqParams) *httptest.ResponseRecorder {
	req := httptest.NewRequest(p.method, p.path, bytes.NewReader(nil))
	if strings.Compare(p.entrance, "") != 0 {
		req.Header.Set("EntranceCode", entranceHeader(p.entrance))
	}
	if strings.Compare(p.cookie, "") != 0 {
		req.Header.Set("Cookie", p.cookie)
	}
	rec := httptest.NewRecorder()
	p.e.ServeHTTP(rec, req)
	return rec
}

// TestEntranceGuard 安全入口启用后的中间件拦截行为。
func TestEntranceGuard(t *testing.T) {
	e, entrance := newEntranceServer(t)

	// 1. 无入口头 → 401 拦截
	if rec := doReq(doReqParams{e: e, method: http.MethodGet, path: "/api/user/info", entrance: "", cookie: ""}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("无入口头应 401，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// 2. 错误入口头 → 401
	if rec := doReq(doReqParams{e: e, method: http.MethodGet, path: "/api/user/info", entrance: "wrong-entrance", cookie: ""}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("错误入口头应 401，实际 %d", rec.Code)
	}
	// 3. 正确入口头但未登录 → 401（放行到登录校验）
	if rec := doReq(doReqParams{e: e, method: http.MethodGet, path: "/api/user/info", entrance: entrance, cookie: ""}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录应 401，实际 %d", rec.Code)
	}
	// 4. 白名单：/api/auth/entry 无需入口可达
	if rec := doReq(doReqParams{e: e, method: http.MethodGet, path: "/api/auth/entry", entrance: "", cookie: ""}); rec.Code != http.StatusOK {
		t.Fatalf("entry 白名单应 200，实际 %d", rec.Code)
	}
	// 5. 白名单：/api/auth/safe-entry-guide 无需入口可达
	if rec := doReq(doReqParams{e: e, method: http.MethodGet, path: "/api/auth/safe-entry-guide", entrance: "", cookie: ""}); rec.Code != http.StatusOK {
		t.Fatalf("safe-entry-guide 白名单应 200，实际 %d", rec.Code)
	}
	// 5a. 白名单：/api/auth/captcha 无需入口可达（登录页硬前置；入口被重置后
	// 浏览器可能携带旧入口，被 401 表现为验证码无法显示）
	if rec := doReq(doReqParams{e: e, method: http.MethodGet, path: "/api/auth/captcha", entrance: "", cookie: ""}); rec.Code != http.StatusOK {
		t.Fatalf("captcha 白名单应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// 5b. 白名单：/api/auth/sm2-key 无需入口可达（登录密码加密公钥，同理）
	if rec := doReq(doReqParams{e: e, method: http.MethodGet, path: "/api/auth/sm2-key", entrance: "", cookie: ""}); rec.Code != http.StatusOK {
		t.Fatalf("sm2-key 白名单应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// 6. 登录接口同样被拦截：无入口头 → 401
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader([]byte(`{}`)))
	rec2 := httptest.NewRecorder()
	e.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("无入口头登录应 401，实际 %d", rec2.Code)
	}
	_ = rec

	// 7. 带入口头完整登录 → 成功；之后凭 SecurityEntrance Cookie 免头访问受保护接口
	cookie, token := entranceLogin(t, entranceLoginParams{e: e, username: "admin", password: "admin123", entrance: entrance})
	if strings.Compare(cookie, "") == 0 || strings.Compare(token, "") == 0 {
		t.Fatalf("带入口登录应返回 cookie 与 token")
	}
	// 7a. 带 Cookie 不带入口头 → 通过（登录已回写 SecurityEntrance Cookie）
	if rec := doReq(doReqParams{e: e, method: http.MethodGet, path: "/api/user/info", entrance: "", cookie: cookie}); rec.Code != http.StatusOK {
		t.Fatalf("凭 Cookie 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	// 7b. 带入口头不带 Cookie → 通过（Bearer 令牌 + EntranceCode 头）
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/api/user/info", bytes.NewReader(nil))
	req3.Header.Set("EntranceCode", entranceHeader(entrance))
	req3.Header.Set("Authorization", "Bearer "+token)
	e.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("Bearer+入口头应 200，实际 %d: %s", rec3.Code, rec3.Body.String())
	}
}

// entranceLoginParams 带入口头走新契约登录的参数。
type entranceLoginParams struct {
	// e 被测 HTTP 处理器
	e http.Handler
	// username 登录用户名
	username string
	// password 登录明文密码（测试内会做 SM2 加密）
	password string
	// entrance 安全入口随机路径
	entrance string
}

// entranceLogin 带入口头走新契约登录（sm2-key → 加密 → /api/login）。
func entranceLogin(t *testing.T, p entranceLoginParams) (string, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/sm2-key", nil)
	req.Header.Set("EntranceCode", entranceHeader(p.entrance))
	p.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("获取 sm2-key 失败: %d %s", rec.Code, rec.Body.String())
	}
	var kr struct {
		Code int `json:"code"`
		Data struct {
			PublicKey string `json:"publicKey"`
			EnvKey    string `json:"envKey"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &kr); err != nil || kr.Code != 200 || strings.Compare(kr.Data.PublicKey, ``) == 0 {
		t.Fatalf("sm2-key 响应异常: %s (err=%v)", rec.Body.String(), err)
	}
	// 登录现在硬前置验证码：取一张并从默认内存 store 读取答案（仅测试辅助）。
	capRec := httptest.NewRecorder()
	capReq := httptest.NewRequest(http.MethodGet, `/api/auth/captcha`, nil)
	capReq.Header.Set(`EntranceCode`, entranceHeader(p.entrance))
	p.e.ServeHTTP(capRec, capReq)
	var capResp struct {
		Code int `json:"code"`
		Data struct {
			CaptchaID string `json:"captchaID"`
		} `json:"data"`
	}
	if err := json.Unmarshal(capRec.Body.Bytes(), &capResp); err != nil || capResp.Code != http.StatusOK || strings.Compare(capResp.Data.CaptchaID, ``) == 0 {
		t.Fatalf(`获取验证码失败: %s (err=%v)`, capRec.Body.String(), err)
	}
	captchaCode := base64Captcha.DefaultMemStore.Get(capResp.Data.CaptchaID, false)
	if strings.Compare(captchaCode, ``) == 0 {
		t.Fatal(`验证码答案缺失`)
	}
	cipher := sm2EncryptForLogin(t, kr.Data.PublicKey, kr.Data.EnvKey, p.password)
	body, _ := json.Marshal(map[string]string{
		`user`: p.username, `pass`: cipher,
		`captchaId`: capResp.Data.CaptchaID, `code`: captchaCode,
	})
	req2 := httptest.NewRequest(http.MethodPost, `/api/login`, bytes.NewReader(body))
	req2.Header.Set(`Content-Type`, `application/json`)
	req2.Header.Set(`EntranceCode`, entranceHeader(p.entrance))
	rec2 := httptest.NewRecorder()
	p.e.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("登录失败: %d %s", rec2.Code, rec2.Body.String())
	}
	var lr struct {
		Code int `json:"code"`
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &lr)
	cookie := ``
	for _, sc := range rec2.Header().Values(`Set-Cookie`) {
		pair := sc
		if idx := indexByte(pair, ';'); idx >= 0 {
			pair = pair[:idx]
		}
		if idx := indexByte(pair, '='); idx > 0 {
			cookie += pair[:idx] + `=` + pair[idx+1:] + `; `
		}
	}
	return cookie, lr.Data.Token
}
