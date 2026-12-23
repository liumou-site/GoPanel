package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPInitializeNegotiatesProtocolVersion(t *testing.T) {
	key, r := setupMCPEnv(t)
	_, resp := postRPC(rpcCall{
		t: t, engine: r, key: key, method: `initialize`,
		params: map[string]any{`protocolVersion`: `2025-03-26`, `capabilities`: map[string]any{}, `clientInfo`: map[string]any{`name`: `test`}},
	})
	result, _ := resp[`result`].(map[string]any)
	if result == nil || result[`protocolVersion`] != `2025-03-26` {
		t.Fatalf(`应返回客户端请求且受支持的协议版本: %v`, result)
	}
	if strings.Compare(result[`instructions`].(string), ``) == 0 {
		t.Fatal(`initialize 应返回 instructions`)
	}
	_, resp = postRPC(rpcCall{
		t: t, engine: r, key: key, method: `initialize`,
		params: map[string]any{`protocolVersion`: `2099-01-01`},
	})
	result, _ = resp[`result`].(map[string]any)
	if result == nil || result[`protocolVersion`] != protocolVersion {
		t.Fatalf(`未知版本应回退服务端默认版本: %v`, result)
	}
}

func TestMCPBatchAndNotification(t *testing.T) {
	key, r := setupMCPEnv(t)
	body := `[{"jsonrpc":"2.0","method":"notifications/initialized"},` +
		`{"jsonrpc":"2.0","id":1,"method":"ping"},` +
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}]`
	req := httptest.NewRequest(http.MethodPost, `/api/mcp`, strings.NewReader(body))
	req.RemoteAddr = `127.0.0.1:12345`
	req.Header.Set(`X-API-Key`, key)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf(`批量请求状态码异常: %d %s`, rec.Code, rec.Body.String())
	}
	var resps []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resps); err != nil {
		t.Fatalf(`批量响应不是数组: %v / %s`, err, rec.Body.String())
	}
	if len(resps) != 2 {
		t.Fatalf(`通知不应产生响应，期望 2 条结果，实际 %d: %s`, len(resps), rec.Body.String())
	}
	// 纯通知批量返回 202
	req = httptest.NewRequest(http.MethodPost, `/api/mcp`, bytes.NewBufferString(`[{"jsonrpc":"2.0","method":"notifications/initialized"}]`))
	req.RemoteAddr = `127.0.0.1:12345`
	req.Header.Set(`X-API-Key`, key)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf(`纯通知批量应返回 202，实际 %d %s`, rec.Code, rec.Body.String())
	}
}

func TestMCPGETMethodNotAllowed(t *testing.T) {
	key, r := setupMCPEnv(t)
	req := httptest.NewRequest(http.MethodGet, `/api/mcp`, nil)
	req.RemoteAddr = `127.0.0.1:12345`
	req.Header.Set(`X-API-Key`, key)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed || strings.Compare(rec.Header().Get(`Allow`), `POST`) != 0 {
		t.Fatalf(`GET 应返回 405 + Allow: POST，实际 %d header=%q`, rec.Code, rec.Header().Get(`Allow`))
	}
}
