package aiassistant

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/internalinvoke"
	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
)

func TestSanitizeManageAPIPath(t *testing.T) {
	good := []struct{ in, want string }{
		{`/api/store/installed`, `/api/store/installed`},
		{`/api/manager/container/containers?all=true`, `/api/manager/container/containers?all=true`},
		{`/api/proxy/sites/`, `/api/proxy/sites`},
	}
	for _, tc := range good {
		got, err := sanitizeManageAPIPath(tc.in)
		if err != nil || strings.Compare(got, tc.want) != 0 {
			t.Fatalf(`应放行 %q -> %q，实际 %q / %v`, tc.in, tc.want, got, err)
		}
	}
	bad := []string{
		``, `/etc/passwd`, `http://evil/api/store`, `/api/auth/login`, `/api/mcp`,
		`/api/manager/file/list`, `/api/manager/settings`, `/api/backup/export`,
		`/api/store/installed/1/export/package`, `/api/manager/container/container_export`,
		`/api/manager/container/container_file_download`, `/api/manager/container/abc/exec`,
		`/api/manager/database/terminal_ws`, `/api/tasks/abc/private-keys`,
		`/api/../auth/login`,
	}
	for _, raw := range bad {
		if got, err := sanitizeManageAPIPath(raw); err == nil {
			t.Fatalf(`应拒绝非法路径 %q，实际放行 %q`, raw, got)
		}
	}
}

// manageTestStub 捕获服务层转发的请求。
type manageTestStub struct {
	method, path, query, contentType, keyID, body string
	calls                                         int
}

func (s *manageTestStub) invoker(r *http.Request) (int, []byte) {
	s.calls++
	var b []byte
	if r.Body != nil {
		b, _ = io.ReadAll(r.Body)
	}
	s.method, s.path, s.query = r.Method, r.URL.Path, r.URL.RawQuery
	s.contentType, s.keyID, s.body = r.Header.Get(`Content-Type`), internalinvoke.APIKeyID(r), string(b)
	return http.StatusOK, []byte(`{"code":200,"data":{"ok":true}}`)
}

func TestPanelAPIRequestScopedGuardsAndForwards(t *testing.T) {
	svc := setupToolsEnv(t)
	stub := &manageTestStub{}
	SetInvoker(stub.invoker)
	if err := apikey.SetEnabled(true); err != nil {
		t.Fatalf(`开启 API Key 失败: %v`, err)
	}
	readKey, err := apikey.Create(apikey.CreateInput{
		Name: `mcp-read`, Whitelist: []string{`127.0.0.1`}, CreatedBy: `admin`,
		Permissions: []apikey.Permission{{Resource: `mcp`, Actions: []string{`read`}}},
	})
	if err != nil {
		t.Fatalf(`创建只读 Key 失败: %v`, err)
	}
	writeKey, err := apikey.Create(apikey.CreateInput{
		Name: `mcp-write`, Whitelist: []string{`127.0.0.1`}, CreatedBy: `admin`,
		Permissions: []apikey.Permission{{Resource: `mcp`, Actions: []string{`read`, `write`}}},
	})
	if err != nil {
		t.Fatalf(`创建管理 Key 失败: %v`, err)
	}
	// 1) 开关关闭：拒绝
	if _, err = svc.PanelAPIRequestScoped(`admin`, writeKey.ID, &aidata.PanelAPIRequest{Method: `GET`, Path: `/api/store/installed`}); err == nil || !strings.Contains(err.Error(), `MCP 管理未开启`) {
		t.Fatalf(`开关关闭应拒绝: %v`, err)
	}
	on := true
	if _, err = svc.SaveToolSettings(&aidata.SaveToolSettingsRequest{MCPManageEnabled: &on}); err != nil {
		t.Fatalf(`开启 MCP 管理失败: %v`, err)
	}
	if !svc.MCPManageAvailable() || !svc.ToolSettingsView().MCPManageEnabled {
		t.Fatal(`MCP 管理开关读写不一致`)
	}
	// 2) 缺 mcp:write：拒绝
	if _, err = svc.PanelAPIRequestScoped(`admin`, readKey.ID, &aidata.PanelAPIRequest{Method: `GET`, Path: `/api/store/installed`}); err == nil || !strings.Contains(err.Error(), `mcp:write`) {
		t.Fatalf(`缺 mcp:write 应拒绝: %v`, err)
	}
	// 3) 正常写操作转发：方法/路径/查询串/请求体/内部 API Key 标识
	res, err := svc.PanelAPIRequestScoped(`admin`, writeKey.ID, &aidata.PanelAPIRequest{Method: `post`, Path: `/api/store/apps/1379/apply?dry=1`, Body: []byte(`{"execute":true}`)})
	if err != nil || res.Status != http.StatusOK || !strings.Contains(res.Body, `"ok":true`) {
		t.Fatalf(`管理调用失败: res=%+v err=%v`, res, err)
	}
	if stub.calls != 1 || stub.method != http.MethodPost || stub.path != `/api/store/apps/1379/apply` || stub.query != `dry=1` ||
		stub.contentType != `application/json` || stub.keyID != writeKey.ID || stub.body != `{"execute":true}` {
		t.Fatalf(`转发请求不符: %+v`, stub)
	}
	// 4) 不允许的方法 / 非法 JSON / 超出路径白名单
	if _, err = svc.PanelAPIRequestScoped(`admin`, writeKey.ID, &aidata.PanelAPIRequest{Method: `TRACE`, Path: `/api/store/installed`}); err == nil {
		t.Fatal(`TRACE 应拒绝`)
	}
	if _, err = svc.PanelAPIRequestScoped(`admin`, writeKey.ID, &aidata.PanelAPIRequest{Method: `POST`, Path: `/api/store/apps/1379/apply`, Body: []byte(`{bad`)}); err == nil {
		t.Fatal(`非法 JSON 请求体应拒绝`)
	}
	if _, err = svc.PanelAPIRequestScoped(`admin`, writeKey.ID, &aidata.PanelAPIRequest{Method: `DELETE`, Path: `/api/auth/user`}); err == nil {
		t.Fatal(`敏感路径应拒绝`)
	}
}
