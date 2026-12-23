package mcp

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/internalinvoke"
	aiassistantdata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/service/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"

	"github.com/gin-gonic/gin"
)

// capturedManageReq 进程内接口调用桩捕获的请求。
type capturedManageReq struct {
	method      string
	path        string
	query       string
	body        string
	contentType string
	keyID       string
}

// manageStub 返回带捕获与自定义响应的 invoker 桩。
type manageStub struct {
	mu       sync.Mutex
	reqs     []capturedManageReq
	status   int
	respBody string
}

func (s *manageStub) invoker(r *http.Request) (int, []byte) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	s.mu.Lock()
	s.reqs = append(s.reqs, capturedManageReq{
		method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: string(body),
		contentType: r.Header.Get(`Content-Type`), keyID: internalinvoke.APIKeyID(r),
	})
	s.mu.Unlock()
	if s.status != 0 {
		return s.status, []byte(s.respBody)
	}
	return http.StatusOK, []byte(`{"code":200,"message":"操作成功","data":{"ok":true}}`)
}

func (s *manageStub) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reqs)
}

func (s *manageStub) last() capturedManageReq {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reqs[len(s.reqs)-1]
}

// setupManageEnv 初始化 MCP 环境并开启管理开关，返回具备 mcp:write 的 Key/ID 与桩。
func setupManageEnv(t *testing.T) (key string, keyID string, engine *gin.Engine, stub *manageStub) {
	t.Helper()
	_, engine = setupMCPEnv(t)
	created, err := apikey.Create(apikey.CreateInput{
		Name: `mcp-manage`, Whitelist: []string{`127.0.0.1`}, CreatedBy: `admin`,
		Permissions: []apikey.Permission{
			{Resource: `mcp`, Actions: []string{`read`, `write`}},
			{Resource: `dashboard`, Actions: []string{`read`}},
			{Resource: `store`, Actions: []string{`read`, `write`}},
		},
	})
	if err != nil {
		t.Fatalf(`创建管理 Key 失败: %v`, err)
	}
	setManageEnabled(t, true)
	stub = &manageStub{}
	aiassistant.SetInvoker(stub.invoker)
	t.Cleanup(func() { aiassistant.SetInvoker(nil) })
	return created.Key, created.ID, engine, stub
}

func setManageEnabled(t *testing.T, on bool) {
	t.Helper()
	if _, err := aiassistant.NewService().SaveToolSettings(&aiassistantdata.SaveToolSettingsRequest{MCPManageEnabled: &on}); err != nil {
		t.Fatalf(`保存 MCP 管理开关失败: %v`, err)
	}
}

func toolNames(t *testing.T, engine *gin.Engine, key string) []string {
	t.Helper()
	_, resp := postRPC(rpcCall{t: t, engine: engine, key: key, method: `tools/list`})
	result, _ := resp[`result`].(map[string]any)
	rawTools, _ := result[`tools`].([]any)
	names := make([]string, 0, len(rawTools))
	for _, item := range rawTools {
		m, _ := item.(map[string]any)
		if name, _ := m[`name`].(string); name != `` {
			names = append(names, name)
		}
	}
	return names
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if strings.Compare(item, want) == 0 {
			return true
		}
	}
	return false
}

func callPanelAPI(t *testing.T, engine *gin.Engine, key string, args map[string]any) map[string]any {
	t.Helper()
	_, resp := postRPC(rpcCall{t: t, engine: engine, key: key, method: `tools/call`, params: map[string]any{
		`name`: panelAPITool, `arguments`: args,
	}})
	result, _ := resp[`result`].(map[string]any)
	if result == nil {
		t.Fatalf(`panel_api 缺少 result: %v`, resp)
	}
	return result
}

func resultText(t *testing.T, result map[string]any) string {
	t.Helper()
	content, _ := result[`content`].([]any)
	if len(content) == 0 {
		t.Fatalf(`缺少 content: %v`, result)
	}
	first, _ := content[0].(map[string]any)
	text, _ := first[`text`].(string)
	return text
}

func TestMCPPanelAPIToolVisibility(t *testing.T) {
	// 未开启 MCP 管理总开关：即使 Key 有 mcp:write 也不透出
	_, engine := setupMCPEnv(t)
	created, err := apikey.Create(apikey.CreateInput{
		Name: `mcp-write-only`, Whitelist: []string{`127.0.0.1`}, CreatedBy: `admin`,
		Permissions: []apikey.Permission{{Resource: `mcp`, Actions: []string{`read`, `write`}}},
	})
	if err != nil {
		t.Fatalf(`创建 Key 失败: %v`, err)
	}
	if names := toolNames(t, engine, created.Key); containsString(names, panelAPITool) {
		t.Fatalf(`管理开关关闭时不应透出 panel_api: %v`, names)
	}
	setManageEnabled(t, true)
	// 只有 mcp:read 的普通 Key 仍不可见
	key, _, engine2, _ := setupManageEnv(t)
	if names := toolNames(t, engine2, key); !containsString(names, panelAPITool) {
		t.Fatalf(`开启开关且 Key 有 mcp:write 应透出 panel_api: %v`, names)
	}
	res := callPanelAPI(t, engine2, key, map[string]any{`method`: `GET`, `path`: `/api/dashboard/summary`})
	if res[`isError`] == true {
		t.Fatalf(`管理调用不应报错: %v`, res)
	}
	// 没有 mcp:write 的旧 Key：tools/list 不透出 panel_api，直接调用也拒绝
	legacyKey, legacyEngine := setupMCPEnv(t)
	setManageEnabled(t, true)
	if names := toolNames(t, legacyEngine, legacyKey); containsString(names, panelAPITool) {
		t.Fatalf(`无 mcp:write 的 Key 不应看到 panel_api: %v`, names)
	}
	res = callPanelAPI(t, legacyEngine, legacyKey, map[string]any{`method`: `GET`, `path`: `/api/dashboard/summary`})
	if res[`isError`] != true || !strings.Contains(resultText(t, res), `mcp:write`) {
		t.Fatalf(`缺少 mcp:write 权限应拒绝: %v`, res)
	}
}

func TestMCPPanelAPICallForwardsMethodBodyAndKey(t *testing.T) {
	key, keyID, engine, stub := setupManageEnv(t)
	body := map[string]any{`execute`: true, `values`: map[string]any{`HTTP_PORT`: `12337`}}
	res := callPanelAPI(t, engine, key, map[string]any{
		`method`: `POST`, `path`: `/api/store/apps/1379/apply`, `body`: body,
	})
	if res[`isError`] == true {
		t.Fatalf(`管理调用不应失败: %v`, res)
	}
	text := resultText(t, res)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf(`结果不是 JSON: %v / %s`, err, text)
	}
	if parsed[`status`] != float64(200) || !strings.Contains(parsed[`body`].(string), `"ok":true`) {
		t.Fatalf(`接口结果不符: %v`, parsed)
	}
	if stub.count() != 1 {
		t.Fatalf(`应调用一次接口，实际 %d`, stub.count())
	}
	got := stub.last()
	if got.method != http.MethodPost || got.path != `/api/store/apps/1379/apply` || got.contentType != `application/json` || got.keyID != keyID {
		t.Fatalf(`转发请求不符: %+v (want keyID=%s)`, got, keyID)
	}
	var gotBody map[string]any
	if bodyErr := json.Unmarshal([]byte(got.body), &gotBody); bodyErr != nil || gotBody[`execute`] != true {
		t.Fatalf(`请求体转发不符: %s err=%v`, got.body, bodyErr)
	}
	// GET 带查询串：保留 query
	res = callPanelAPI(t, engine, key, map[string]any{`method`: `GET`, `path`: `/api/tasks/abc/logs?tail=20`})
	if res[`isError`] == true {
		t.Fatalf(`GET 调用不应失败: %v`, res)
	}
	got = stub.last()
	if got.method != http.MethodGet || got.query != `tail=20` || got.path != `/api/tasks/abc/logs` {
		t.Fatalf(`查询串转发不符: %+v`, got)
	}
}

func TestMCPPanelAPIRejectsUnsafePathsAndMethods(t *testing.T) {
	key, _, engine, stub := setupManageEnv(t)
	badArgs := []map[string]any{
		{`method`: `GET`, `path`: `/api/auth/login`},
		{`method`: `GET`, `path`: `/api/mcp`},
		{`method`: `GET`, `path`: `/api/manager/file/list`},
		{`method`: `GET`, `path`: `/api/manager/settings`},
		{`method`: `POST`, `path`: `/api/backup/export`},
		{`method`: `POST`, `path`: `/api/store/installed/1/export/package`},
		{`method`: `GET`, `path`: `/api/manager/container/container_export`},
		{`method`: `GET`, `path`: `/api/manager/container/container_file_download`},
		{`method`: `POST`, `path`: `/api/manager/container/abc/exec`},
		{`method`: `GET`, `path`: `/api/tasks/download`},
		{`method`: `GET`, `path`: `/etc/passwd`},
		{`method`: `GET`, `path`: `http://evil.example/api/store/installed`},
		{`method`: `TRACE`, `path`: `/api/store/installed`},
		{`method`: ``, `path`: `/api/store/installed`},
	}
	for _, args := range badArgs {
		res := callPanelAPI(t, engine, key, args)
		if res[`isError`] != true {
			t.Fatalf(`应拒绝非法管理调用 %v，实际 %v`, args, res)
		}
	}
	if stub.count() != 0 {
		t.Fatalf(`非法请求不应触达内部接口，实际触达 %d 次`, stub.count())
	}
}

func TestMCPPanelAPIHTTPErrorIsReported(t *testing.T) {
	key, _, engine, stub := setupManageEnv(t)
	stub.status = http.StatusForbidden
	stub.respBody = `{"code":403,"message":"API Key 无权访问该资源"}`
	res := callPanelAPI(t, engine, key, map[string]any{`method`: `POST`, `path`: `/api/store/apps/1/apply`})
	if res[`isError`] != true || !strings.Contains(resultText(t, res), `403`) {
		t.Fatalf(`下游 4xx 应作为错误返回: %v`, res)
	}
}
