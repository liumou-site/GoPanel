// ssh_terminal_security_test.go 宿主机终端安全码的准入语义（handler 级）：
//
//	未设置安全码 → 只能走 IP 白名单（强制，不存在无凭据放行）
//	安全码正确   → 即使来源 IP 不在白名单也能签发终端票据 / 建立 WS
//	首次设置     → 要求来源 IP 在白名单内（否则白名单被「先设码再绕行」击穿）
//	修改         → 必须携带正确的旧码
//	失败过多     → 临时锁定（429），不静默放行
package ssh

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestMain 固定主密钥（安全码摘要依赖它），并准备一个带 KV 表的临时库。
func TestMain(m *testing.M) {
	_ = os.Setenv(secret.EnvKey, `gopanel-handler-ssh-termsecurity-test-key`)
	os.Exit(m.Run())
}

// newTerminalSecurityEngine 起一个已登录（CtxUserID = 1）的测试引擎。
func newTerminalSecurityEngine(t *testing.T) *gin.Engine {
	t.Helper()
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "handler-termsecurity.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	// 白名单默认空（= 拒绝所有来源），测试按需覆盖
	if err := sshs.SetTerminalAllowList(nil, `config.toml`); err != nil {
		t.Fatalf("清空白名单失败: %v", err)
	}
	t.Cleanup(func() { _ = sshs.SetTerminalAllowList(nil, `config.toml`) })
	sshs.ClearTerminalGate()

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set(middleware.CtxUserID, `1`)
		c.Next()
	})
	h := New()
	h.Register(engine.Group(`/api/ssh`))
	h.RegisterPublic(engine.Group(`/api/ssh`))
	return engine
}

// terminalReq 一次终端域测试请求（方法 / 路径 / 来源 IP / JSON body）。
type terminalReq struct {
	method string // HTTP 方法
	path   string // 请求路径
	ip     string // 来源 IP（准入判定的依据）
	body   string // JSON 请求体（空串表示无体）
}

// doTerminalRequest 发起一次请求（可指定来源 IP 与 JSON body）。
func doTerminalRequest(engine *gin.Engine, r terminalReq) *httptest.ResponseRecorder {
	req := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
	if strings.Compare(r.body, ``) != 0 {
		req.Header.Set(`Content-Type`, `application/json`)
	}
	req.RemoteAddr = r.ip + `:54321`
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

// TestTerminalTicketRequiresSecurityCode 未设置安全码时强制走白名单；
// 设置后：不带码/错码被拒，正确码放行，且本次会话后续免输。
func TestTerminalTicketRequiresSecurityCode(t *testing.T) {
	engine := newTerminalSecurityEngine(t)
	const ip = `192.0.2.10`

	// 1) 未设置安全码 + 来源不在白名单 → 403
	rec := doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_ticket`, ip: ip, body: ``})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("未设置安全码且 IP 不在白名单应 403，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 2) 设置安全码（模拟已在白名单来源完成设置）
	if _, err := sshs.SetTerminalSecurityCode(`code-1234`, ``); err != nil {
		t.Fatalf("设置安全码失败: %v", err)
	}

	// 3) 不带安全码 → 403，且提示需要安全码
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_ticket`, ip: ip, body: ``})
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `安全码`) {
		t.Fatalf("缺少安全码应 403 并提示输入，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 4) 错误安全码 → 403
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_ticket`, ip: ip, body: `{"code":"wrong-code"}`})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("错误安全码应 403，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 5) 正确安全码 → 放行（root 环境 200 + 票据；非 root 环境 400 环境不支持，
	//    两者都证明已通过准入，与 403 明确区分）
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_ticket`, ip: ip, body: `{"code":"code-1234"}`})
	if rec.Code == http.StatusForbidden {
		t.Fatalf("正确安全码不应被拒: %s", rec.Body.String())
	}
	ticket := decodeTerminalTicket(t, rec.Body.Bytes())

	// 6) 同一会话再次签票：门禁生效，不必重复输入
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_ticket`, ip: ip, body: ``})
	if rec.Code == http.StatusForbidden {
		t.Fatalf("已通过校验的会话不应再次要求安全码: %s", rec.Body.String())
	}

	// 7) WS 端点：安全码放行的票据不再要求 IP 命中白名单
	if strings.Compare(ticket, ``) != 0 {
		rec = doTerminalRequest(engine, terminalReq{
			method: http.MethodGet, path: `/api/ssh/terminal?ticket=` + ticket, ip: ip,
		})
		if rec.Code == http.StatusForbidden {
			t.Fatalf("安全码放行的票据不应被 IP 校验再挡一次: %s", rec.Body.String())
		}
	}

	// 8) 安全码状态接口：已设置 + 本会话已通过
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodGet, path: `/api/ssh/terminal_security`, ip: ip, body: ``})
	var status struct {
		Data struct {
			HasCode  bool `json:"has_code"`
			Verified bool `json:"verified"`
			Required bool `json:"required"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("状态响应解析失败: %v", err)
	}
	if !status.Data.HasCode || !status.Data.Verified || status.Data.Required {
		t.Fatalf("状态不符: %s", rec.Body.String())
	}
}

// TestTerminalSecuritySetRules 首次设置要求白名单来源；修改必须携带旧码。
func TestTerminalSecuritySetRules(t *testing.T) {
	engine := newTerminalSecurityEngine(t)
	const ip = `192.0.2.20`

	// 首次设置：来源不在白名单 → 403（防止「先设码再绕行」）
	rec := doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_security`, ip: ip, body: `{"code":"first-code"}`})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("首次设置来源不在白名单应 403，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 把该来源加入白名单后允许首次设置
	if err := sshs.SetTerminalAllowList([]string{ip}, `config.toml`); err != nil {
		t.Fatalf("注入白名单失败: %v", err)
	}
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_security`, ip: ip, body: `{"code":"first-code"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("白名单来源首次设置应成功，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 修改：旧码错误 → 403；旧码正确 → 200
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_security`, ip: ip, body: `{"code":"next-code","old_code":"bad"}`})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("旧码错误应 403，实际 %d: %s", rec.Code, rec.Body.String())
	}
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_security`, ip: ip, body: `{"code":"next-code","old_code":"first-code"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("旧码正确应允许改码，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 长度校验
	rec = doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_security`, ip: ip, body: `{"code":"ab","old_code":"next-code"}`})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("过短安全码应 400，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

// TestTerminalSecurityVerifyThrottle 连续输错安全码会被临时锁定（429）。
func TestTerminalSecurityVerifyThrottle(t *testing.T) {
	engine := newTerminalSecurityEngine(t)
	const ip = `192.0.2.30`
	if _, err := sshs.SetTerminalSecurityCode(`code-5678`, ``); err != nil {
		t.Fatalf("设置安全码失败: %v", err)
	}

	for i := 0; i < 5; i++ {
		rec := doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_security/verify`, ip: ip, body: `{"code":"bad-code"}`})
		if rec.Code == http.StatusOK {
			t.Fatalf("第 %d 次错误安全码不应通过", i+1)
		}
	}
	rec := doTerminalRequest(engine, terminalReq{method: http.MethodPost, path: `/api/ssh/terminal_security/verify`, ip: ip, body: `{"code":"code-5678"}`})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("失败次数超限后应 429（即使安全码正确），实际 %d: %s", rec.Code, rec.Body.String())
	}
}

// decodeTerminalTicket 从响应体解析票据（非 200 响应返回空串）。
func decodeTerminalTicket(t *testing.T, body []byte) string {
	t.Helper()
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Ticket string `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return ``
	}
	return resp.Data.Ticket
}
