package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// setupMCPEnv 准备隔离 SQLite 库 + 已启用的 API Key。
func setupMCPEnv(t *testing.T) (string, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "mcp.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	store.SetDefault(db)
	if err = store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	t.Cleanup(func() {
		store.SetDefault(nil)
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	if err = apikey.SetEnabled(true); err != nil {
		t.Fatalf("启用 API Key 失败: %v", err)
	}
	key, err := apikey.Create(apikey.CreateInput{
		Name: `mcp-test`, Whitelist: []string{`127.0.0.1`}, CreatedBy: `admin`,
		Permissions: []apikey.Permission{
			{Resource: `mcp`, Actions: []string{`read`}},
			{Resource: `dashboard`, Actions: []string{`read`}},
		},
	})
	if err != nil {
		t.Fatalf("创建 API Key 失败: %v", err)
	}
	r := gin.New()
	New().Register(r.Group(`/api/mcp`))
	return key.Key, r
}

// rpcCall 一次 JSON-RPC 测试调用的入参（收成结构体以控制函数参数数量）。
type rpcCall struct {
	t      *testing.T
	engine *gin.Engine
	key    string // X-API-Key；空串表示不携带（用于鉴权失败用例）
	method string
	params any
}

// postRPC 向 MCP 端点发起一次 JSON-RPC 调用并解析响应。
func postRPC(call rpcCall) (*httptest.ResponseRecorder, map[string]any) {
	call.t.Helper()
	body, err := json.Marshal(map[string]any{
		`jsonrpc`: `2.0`, `id`: 1, `method`: call.method, `params`: call.params,
	})
	if err != nil {
		call.t.Fatalf("构造请求失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, `/api/mcp`, bytes.NewReader(body))
	req.RemoteAddr = `127.0.0.1:12345`
	if strings.Compare(call.key, ``) != 0 {
		req.Header.Set(`X-API-Key`, call.key)
	}
	rec := httptest.NewRecorder()
	call.engine.ServeHTTP(rec, req)
	resp := map[string]any{}
	if rec.Code == http.StatusOK {
		if jerr := json.Unmarshal(rec.Body.Bytes(), &resp); jerr != nil {
			call.t.Fatalf("响应不是 JSON：%v / %s", jerr, rec.Body.String())
		}
	}
	return rec, resp
}

func TestMCPInitialize(t *testing.T) {
	key, r := setupMCPEnv(t)
	rec, resp := postRPC(rpcCall{t: t, engine: r, key: key, method: `initialize`})
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize 状态码异常: %d %s", rec.Code, rec.Body.String())
	}
	if resp[`error`] != nil {
		t.Fatalf("initialize 不应返回错误: %v", resp[`error`])
	}
	result, _ := resp[`result`].(map[string]any)
	if result == nil || result[`protocolVersion`] != protocolVersion {
		t.Fatalf("initialize 结果缺少协议版本: %v", result)
	}
}

func TestMCPAuthRequired(t *testing.T) {
	_, r := setupMCPEnv(t)
	rec, _ := postRPC(rpcCall{t: t, engine: r, method: `initialize`})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无 Key 应 401，实际 %d", rec.Code)
	}
	rec, _ = postRPC(rpcCall{t: t, engine: r, key: `gpk_invalid`, method: `initialize`})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无效 Key 应 401，实际 %d", rec.Code)
	}
}

func TestMCPToolsListFollowsSwitches(t *testing.T) {
	key, r := setupMCPEnv(t)
	_, resp := postRPC(rpcCall{t: t, engine: r, key: key, method: `tools/list`})
	result, _ := resp[`result`].(map[string]any)
	if result == nil {
		t.Fatalf("tools/list 缺少 result: %v", resp)
	}
	tools, _ := result[`tools`].([]any)
	// 默认开关全关：只有 panel_overview
	if len(tools) != 1 {
		t.Fatalf("默认应只透出 panel_overview，实际 %d 个", len(tools))
	}
	first, _ := tools[0].(map[string]any)
	if first[`name`] != panelOverviewTool {
		t.Fatalf("首个工具应为 panel_overview，实际 %v", first[`name`])
	}
}

func TestMCPCallPanelOverview(t *testing.T) {
	key, r := setupMCPEnv(t)
	_, resp := postRPC(rpcCall{t: t, engine: r, key: key, method: `tools/call`, params: map[string]any{
		`name`: panelOverviewTool, `arguments`: map[string]any{},
	}})
	result, _ := resp[`result`].(map[string]any)
	if result == nil {
		t.Fatalf("tools/call 缺少 result: %v", resp)
	}
	content, _ := result[`content`].([]any)
	if len(content) == 0 {
		t.Fatalf("panel_overview 缺少 content: %v", result)
	}
	first, _ := content[0].(map[string]any)
	text, _ := first[`text`].(string)
	if !strings.Contains(text, `GoPanel`) {
		t.Fatalf("概览文本异常: %s", text)
	}
}

func TestMCPCallDisabledToolReturnsIsError(t *testing.T) {
	key, r := setupMCPEnv(t)
	_, resp := postRPC(rpcCall{t: t, engine: r, key: key, method: `tools/call`, params: map[string]any{
		`name`: `db_query`, `arguments`: map[string]any{`sql`: `SELECT 1`},
	}})
	result, _ := resp[`result`].(map[string]any)
	if result == nil {
		t.Fatalf("tools/call 缺少 result: %v", resp)
	}
	if result[`isError`] != true {
		t.Fatalf("开关关闭的工具调用应返回 isError: %v", result)
	}
}

func TestMCPUnknownMethod(t *testing.T) {
	key, r := setupMCPEnv(t)
	_, resp := postRPC(rpcCall{t: t, engine: r, key: key, method: `resources/list`})
	errObj, _ := resp[`error`].(map[string]any)
	if errObj == nil || errObj[`code`] != float64(errMethod) {
		t.Fatalf("未知方法应返回 -32601: %v", resp)
	}
}
