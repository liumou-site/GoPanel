package lxcapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func doRename(t *testing.T, name, newName string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, `/containers/`+name+`/rename?name=`+url.QueryEscape(newName), nil)
	rr := httptest.NewRecorder()
	handleRename(rr, req, name)
	return rr
}

func doRenameJSON(t *testing.T, name, newName string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, `/containers/`+name+`/rename`,
		strings.NewReader(`{"name":"`+newName+`"}`))
	req.Header.Set(`Content-Type`, `application/json`)
	rr := httptest.NewRecorder()
	handleRename(rr, req, name)
	return rr
}

// TestHandleRenameQueryParam 回归 Docker Engine API 的 query name 传参：
// Moby 客户端 ContainerRename 不会发送 JSON body，旧实现会误判为空名。
func TestHandleRenameQueryParam(t *testing.T) {
	setupFakeLXC(t)
	if rr := doRename(t, `alpha`, `gamma`); rr.Code != http.StatusNoContent {
		t.Fatalf(`query 改名应返回 204，实际 %d: %s`, rr.Code, rr.Body.String())
	}
}

// TestHandleRenameJSONFallback 保留旧 JSON 调用方式的兼容性。
func TestHandleRenameJSONFallback(t *testing.T) {
	setupFakeLXC(t)
	if rr := doRenameJSON(t, `alpha`, `gamma`); rr.Code != http.StatusNoContent {
		t.Fatalf(`JSON 改名应返回 204，实际 %d: %s`, rr.Code, rr.Body.String())
	}
}

func TestHandleRenameValidatesName(t *testing.T) {
	setupFakeLXC(t)
	// 名称合法性缺失属纵深防御缺口：非法名必须 400 拦下，不触达 lxc-copy。
	for _, bad := range []string{`-bad`, `.hidden`, `bad name`, `a/b`, `x/../y`, strings.Repeat(`a`, 129)} {
		if rr := doRename(t, `alpha`, bad); rr.Code != http.StatusBadRequest {
			t.Fatalf(`非法名 %q 应返回 400，实际 %d`, bad, rr.Code)
		}
	}
	if rr := doRename(t, `alpha`, `   `); rr.Code != http.StatusBadRequest {
		t.Fatalf(`空名应返回 400，实际 %d`, rr.Code)
	}
}

func TestHandleRenameDuplicateRejected(t *testing.T) {
	setupFakeLXC(t)
	if rr := doRename(t, `alpha`, `beta`); rr.Code != http.StatusConflict {
		t.Fatalf(`重名应返回 409，实际 %d`, rr.Code)
	}
}

func TestHandleRenameOK(t *testing.T) {
	setupFakeLXC(t)
	if rr := doRename(t, `alpha`, `gamma`); rr.Code != http.StatusNoContent {
		t.Fatalf(`合法改名应返回 204，实际 %d: %s`, rr.Code, rr.Body.String())
	}
}
