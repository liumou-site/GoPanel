package server_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emmansun/gmsm/sm2"
	"github.com/mojocn/base64Captcha"

	safesvc "cnb.cool/liumou178/GoPanel/internal/service/safeentry"
)

// entranceCodeHeader 返回当前安全入口路径对应的 EntranceCode 头值（base64）；
// 安全入口未启用或未生成路径时返回空串。
//
// 安全入口启用后，前端 client 拦截器会自动给所有 /api 请求带上该头
// （从 URL 的随机路径解析），测试辅助需模拟这一行为，否则登录前置接口
// （sm2-key / login / captcha）会被 EntranceGuard 401 拦截。
func entranceCodeHeader() string {
	p := safesvc.SafeEntry.Path()
	if strings.Compare(p, "") == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString([]byte(p))
}

// withEntrance 安全入口启用时，给请求写入 EntranceCode 头。
func withEntrance(req *http.Request) {
	if h := entranceCodeHeader(); strings.Compare(h, "") != 0 {
		req.Header.Set("EntranceCode", h)
	}
}

// sm2EncryptForLogin 按新前端 sm2.ts 契约加密密码：
// 载荷 {p, e(envKey), t(毫秒)} → base64 → SM2(C1C3C2) → hex。
// publicKeyHex 为 /api/auth/sm2-key 返回的 X||Y（128 位 hex）。
func sm2EncryptForLogin(t *testing.T, publicKeyHex, envKey, password string) string {
	t.Helper()
	if len(publicKeyHex) != 128 {
		t.Fatalf("公钥 hex 长度 = %d，期望 128", len(publicKeyHex))
	}
	xb, err := hex.DecodeString(publicKeyHex[:64])
	if err != nil {
		t.Fatalf("公钥 X 解码失败: %v", err)
	}
	yb, err := hex.DecodeString(publicKeyHex[64:])
	if err != nil {
		t.Fatalf("公钥 Y 解码失败: %v", err)
	}
	pub := &ecdsa.PublicKey{Curve: sm2.P256(), X: new(big.Int).SetBytes(xb), Y: new(big.Int).SetBytes(yb)}
	payload, err := json.Marshal(map[string]any{`p`: password, `e`: envKey, `t`: time.Now().UnixMilli()})
	if err != nil {
		t.Fatalf("载荷序列化失败: %v", err)
	}
	b64 := base64.StdEncoding.EncodeToString(payload)
	cipher, err := sm2.Encrypt(rand.Reader, pub, []byte(b64), nil)
	if err != nil {
		t.Fatalf("SM2 加密失败: %v", err)
	}
	return hex.EncodeToString(cipher)
}

// loginAttempt 一次登录尝试的入参（参数个数规范：helper 也不超过 4 个）。
type loginAttempt struct {
	User      string
	Pass      string
	CaptchaID string
	Code      string
}

// tryLogin 新契约登录尝试：返回响应记录器，供调用方断言状态码/结构。
func tryLogin(t *testing.T, e http.Handler, username, password string) *httptest.ResponseRecorder {
	t.Helper()
	return tryLoginWithCaptcha(t, e, loginAttempt{User: username, Pass: password})
}

// fetchCaptcha 取一张验证码，并读取默认内存 store 中的答案（仅测试辅助）。
func fetchCaptcha(t *testing.T, e http.Handler) (string, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, `/api/auth/captcha`, nil)
	withEntrance(req)
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("获取验证码失败: %d %s", rec.Code, rec.Body.String())
	}
	var cr struct {
		Code int `json:"code"`
		Data struct {
			CaptchaID string `json:"captchaID"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cr); err != nil || cr.Code != 200 || strings.Compare(cr.Data.CaptchaID, ``) == 0 {
		t.Fatalf("验证码响应异常: %s (err=%v)", rec.Body.String(), err)
	}
	code := base64Captcha.DefaultMemStore.Get(cr.Data.CaptchaID, false)
	if strings.Compare(code, ``) == 0 {
		t.Fatalf("验证码答案缺失: %s", cr.Data.CaptchaID)
	}
	return cr.Data.CaptchaID, code
}

// tryLoginWithCaptcha 在 tryLogin 基础上附带验证码字段。
// 未显式提供 CaptchaID 时自动取一张验证码，并从默认内存 store 读取答案，
// 因为登录接口不再接受「缺验证码就跳过」的请求。
func tryLoginWithCaptcha(t *testing.T, e http.Handler, attempt loginAttempt) *httptest.ResponseRecorder {
	t.Helper()
	if strings.Compare(attempt.CaptchaID, ``) == 0 {
		attempt.CaptchaID, attempt.Code = fetchCaptcha(t, e)
	}
	rec := httptest.NewRecorder()
	sm2Req := httptest.NewRequest(http.MethodGet, "/api/auth/sm2-key", nil)
	withEntrance(sm2Req)
	e.ServeHTTP(rec, sm2Req)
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
	cipher := sm2EncryptForLogin(t, kr.Data.PublicKey, kr.Data.EnvKey, attempt.Pass)
	fields := map[string]string{`user`: attempt.User, `pass`: cipher}
	if strings.Compare(attempt.CaptchaID, ``) != 0 {
		fields[`captchaId`] = attempt.CaptchaID
		fields[`code`] = attempt.Code
	}
	body, _ := json.Marshal(fields)
	req := httptest.NewRequest(http.MethodPost, `/api/login`, bytes.NewReader(body))
	req.Header.Set(`Content-Type`, `application/json`)
	withEntrance(req)
	rec2 := httptest.NewRecorder()
	e.ServeHTTP(rec2, req)
	return rec2
}

// newLoginSession 走新契约登录：GET /api/auth/sm2-key → POST /api/login。
// 返回 (会话 cookie 串, 令牌)；格式与 proxyLogin 一致（"name=value; " 拼接）。
func newLoginSession(t *testing.T, e http.Handler, username, password string) (string, string) {
	t.Helper()
	captchaID, captchaCode := fetchCaptcha(t, e)
	rec := httptest.NewRecorder()
	sm2Req := httptest.NewRequest(http.MethodGet, "/api/auth/sm2-key", nil)
	withEntrance(sm2Req)
	e.ServeHTTP(rec, sm2Req)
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
	cipher := sm2EncryptForLogin(t, kr.Data.PublicKey, kr.Data.EnvKey, password)
	body, _ := json.Marshal(map[string]string{`user`: username, `pass`: cipher, `captchaId`: captchaID, `code`: captchaCode})
	req := httptest.NewRequest(http.MethodPost, `/api/login`, bytes.NewReader(body))
	req.Header.Set(`Content-Type`, `application/json`)
	withEntrance(req)
	rec2 := httptest.NewRecorder()
	e.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("登录失败: %d %s", rec2.Code, rec2.Body.String())
	}
	var lr struct {
		Code int `json:"code"`
		Data struct {
			Token    string `json:"token"`
			Username string `json:"username"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &lr); err != nil || lr.Code != 200 || strings.Compare(lr.Data.Token, ``) == 0 {
		t.Fatalf("登录响应异常: %s (err=%v)", rec2.Body.String(), err)
	}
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
