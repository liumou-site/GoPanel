package aiassistant

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/internalinvoke"
	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
)

// MCP 管理工具（panel_api）：在用户显式开启 MCP 管理开关、且 API Key 同时
// 具备 mcp:write 与目标业务资源写权限时，按方法调用面板业务接口。
const (
	ToolPanelAPI     = `panel_api`
	mcpManageBodyMax = 128 << 10
)

// mcpManageAllowedPrefixes 管理工具允许访问的业务域（白名单）。
// 文件管理、系统设置、API Key、用户/RBAC、备份、节点接入、终端/桌面与 AI
// 自身等敏感或管理域不在白名单内，即使会话调用也无法访问。
var mcpManageAllowedPrefixes = []string{
	`/api/dashboard`, `/api/tasks`, `/api/store`, `/api/proxy`, `/api/upstream`,
	`/api/certificate`, `/api/dnsaccount`, `/api/firewall`, `/api/port`,
	`/api/route`, `/api/waf`, `/api/virus`, `/api/cron`, `/api/assetpack`,
	`/api/manager/container`, `/api/manager/database`, `/api/manager/services`,
	`/api/manager/systemd`,
}

// mcpManageDenySegments 即使落在白名单业务域内也一律拒绝的危险出口段
// （按路径段的子串匹配，覆盖 container_export / container_file_download 等命名）。
var mcpManageDenySegments = []string{
	`download`, `export`, `private-key`, `local-key`, `terminal`, `exec`,
}

// PanelAPIRequestScoped 执行一次 MCP 管理接口调用（支持 GET/POST/PUT/DELETE/PATCH）。
// 调用经进程内真实 gin 路由执行，并透传发起用户与 API Key 标识，由目标接口的
// RBAC / APIKeyGuard 按业务权限二次校验，避免 MCP 成为越权通道。
func (s *Service) PanelAPIRequestScoped(uid, keyID string, req *aidata.PanelAPIRequest) (*aidata.APIInvokeResult, error) {
	if req == nil {
		return nil, fmt.Errorf(`缺少 MCP 管理调用参数`)
	}
	if !s.MCPManageAvailable() {
		return nil, fmt.Errorf(`MCP 管理未开启，请在「AI 助手 → 数据工具权限」中打开「允许 MCP 管理面板」`)
	}
	if strings.Compare(keyID, ``) != 0 && !apikey.Authorize(keyID, `mcp`, `write`) {
		return nil, fmt.Errorf(`API Key 缺少 mcp:write 权限，无法通过 MCP 管理面板`)
	}
	if strings.Compare(strings.TrimSpace(uid), ``) == 0 {
		return nil, fmt.Errorf(`缺少用户身份，无法执行 MCP 管理调用`)
	}
	if !internalinvoke.Enabled() {
		return nil, fmt.Errorf(`面板未启用进程内自调用，无法通过 MCP 管理`)
	}
	invokerMu.RLock()
	fn := invoker
	invokerMu.RUnlock()
	if fn == nil {
		return nil, fmt.Errorf(`面板 HTTP 引擎尚未就绪`)
	}
	upperMethod := strings.ToUpper(strings.TrimSpace(req.Method))
	switch upperMethod {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch:
	default:
		return nil, fmt.Errorf(`不支持的 HTTP 方法：%s（仅支持 GET/POST/PUT/DELETE/PATCH）`, req.Method)
	}
	target, err := sanitizeManageAPIPath(req.Path)
	if err != nil {
		return nil, err
	}
	body := []byte(req.Body)
	if len(body) > mcpManageBodyMax {
		return nil, fmt.Errorf(`请求体超出上限（最多 %d 字节）`, mcpManageBodyMax)
	}
	if len(body) > 0 && !json.Valid(body) {
		return nil, fmt.Errorf(`请求体必须是合法 JSON`)
	}
	var reader *bytes.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	var httpReq *http.Request
	if reader != nil {
		httpReq, err = http.NewRequest(upperMethod, target, reader)
	} else {
		httpReq, err = http.NewRequest(upperMethod, target, nil)
	}
	if err != nil {
		return nil, fmt.Errorf(`构造接口请求失败：%v`, err)
	}
	httpReq.Host = apiInternalHost
	httpReq.RemoteAddr = apiInternalSource
	httpReq.Header.Set(`Accept`, `application/json`)
	if len(body) > 0 {
		httpReq.Header.Set(`Content-Type`, `application/json`)
	}
	internalinvoke.MarkScoped(httpReq, uid, keyID)
	start := time.Now()
	status, respBody := fn(httpReq)
	result := &aidata.APIInvokeResult{
		Status:    status,
		Body:      string(respBody),
		ElapsedMs: time.Since(start).Milliseconds(),
	}
	if len(result.Body) > apiMaxResultSize {
		result.Body = result.Body[:apiMaxResultSize]
		result.Truncated = true
	}
	return result, nil
}

// sanitizeManageAPIPath 校验 MCP 管理接口路径：仅 /api/ 白名单业务域、无 host/scheme、
// 无 .. 与危险出口段；保留查询串供列表筛选等 GET 请求使用。
func sanitizeManageAPIPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.Compare(raw, ``) == 0 {
		return ``, fmt.Errorf(`接口路径不能为空`)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ``, fmt.Errorf(`接口路径解析失败：%v`, err)
	}
	if strings.Compare(parsed.Scheme, ``) != 0 || strings.Compare(parsed.Host, ``) != 0 || !strings.HasPrefix(parsed.Path, `/api/`) {
		return ``, fmt.Errorf(`仅允许调用本面板 /api/ 开头的接口路径`)
	}
	if strings.Contains(parsed.Path, `..`) {
		return ``, fmt.Errorf(`接口路径非法`)
	}
	cleaned := strings.TrimSuffix(parsed.Path, `/`)
	allowed := false
	for _, prefix := range mcpManageAllowedPrefixes {
		if strings.Compare(cleaned, prefix) == 0 || strings.HasPrefix(cleaned, prefix+`/`) {
			allowed = true
			break
		}
	}
	if !allowed {
		return ``, fmt.Errorf(`接口 %s 不在 MCP 可管理范围（仅支持容器/应用商店/网站/证书/DNS/安全策略/任务/数据库等业务域）`, parsed.Path)
	}
	for _, part := range strings.Split(parsed.Path, `/`) {
		lower := strings.ToLower(part)
		for _, segment := range mcpManageDenySegments {
			if strings.Contains(lower, segment) {
				return ``, fmt.Errorf(`接口路径包含受限段（导出/下载/私钥/终端/exec），不允许通过 MCP 调用`)
			}
		}
	}
	if strings.Compare(parsed.RawQuery, ``) != 0 {
		return cleaned + `?` + parsed.RawQuery, nil
	}
	return cleaned, nil
}
