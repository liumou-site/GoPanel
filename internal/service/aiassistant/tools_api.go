package aiassistant

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/internalinvoke"
	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

// api_request 工具：让 AI 以 GET 方式调用面板自身 HTTP 接口读取数据。
//
// 安全设计：
//   - 仅放行 GET（只读语义），写接口一律拒绝；
//   - 路径必须以 /api/ 开头且无 host（不能拿它去访问第三方）；
//   - 黑名单排除鉴权/安装/AI 自身/文件/终端/备份等敏感域，以及一切
//     含 download / export / private-keys 段的路径（证书私钥、备份包、密钥列表）；
//   - 进程内经 gin 引擎执行，内部随机令牌旁路鉴权（internalinvoke），
//     身份为发起对话/配置 MCP 的用户，RBAC 与入口守卫语义不变。
const (
	apiInvokeTimeout  = 15 * time.Second
	apiMaxResultSize  = 64 << 10
	apiInternalHost   = `127.0.0.1` // 进程内自调用统一使用回环 Host（Host 白名单恒放行）
	apiInternalSource = `127.0.0.1:9`
)

// apiDenyPrefixes 整段禁用的路径前缀：鉴权、安装、AI 自身（防递归）、
// 文件管理（可读任意文件内容）、数据库管理（含连接串）、终端/桌面/堡垒机、备份。
var apiDenyPrefixes = []string{
	`/api/auth`, `/api/setup`, `/api/ai`, `/api/mcp`, `/api/agent`, `/api/user`,
	`/api/manager/apikey`, `/api/manager/file`, `/api/manager/settings`, `/api/manager/database`,
	`/api/ssh`, `/api/desktop`, `/api/bastion`, `/api/backup`, `/api/rbac`, `/api/nodeagent`,
}

// apiDenySegments 路径中出现即拒绝的段：导出/下载/私钥等敏感资源出口。
var apiDenySegments = []string{`download`, `export`, `private-keys`, `local-keys`, `terminal`, `exec`}

// invokerMu / invoker 进程内 HTTP 执行器（由 server 包装配时注入）。
var (
	invokerMu sync.RWMutex
	invoker   func(r *http.Request) (int, []byte)
)

// SetInvoker 注入进程内 gin 引擎执行器（server.New 完成路由装配后调用一次）。
func SetInvoker(fn func(r *http.Request) (int, []byte)) {
	invokerMu.Lock()
	invoker = fn
	invokerMu.Unlock()
}

// APIRequest 以发起用户身份调用面板 GET 接口（权限开关关闭时拒绝）。
func (s *Service) APIRequest(uid, path string) (*aidata.APIInvokeResult, error) {
	return s.APIRequestScoped(uid, ``, path)
}

// APIRequestScoped 同 APIRequest，并把 API Key 标识透传到内部自调用请求，
// 使目标接口仍受 APIKeyGuard 的 Key 业务权限约束，避免 MCP 成为绕过口。
func (s *Service) APIRequestScoped(uid, keyID, path string) (*aidata.APIInvokeResult, error) {
	if enabled, _ := s.ToolAvailability(); !enabled {
		return nil, fmt.Errorf(`AI 接口查询未开启，请在 AI 助手设置中打开权限`)
	}
	if !internalinvoke.Enabled() {
		return nil, fmt.Errorf(`面板未启用进程内自调用，无法查询接口`)
	}
	invokerMu.RLock()
	fn := invoker
	invokerMu.RUnlock()
	if fn == nil {
		return nil, fmt.Errorf(`面板 HTTP 引擎尚未就绪`)
	}
	target, err := sanitizeAPIPath(path)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf(`构造接口请求失败：%v`, err)
	}
	req.Host = apiInternalHost
	req.RemoteAddr = apiInternalSource
	req.Header.Set(`Accept`, `application/json`)
	internalinvoke.MarkScoped(req, uid, keyID)
	start := time.Now()
	status, body := fn(req)
	elapsed := time.Since(start).Milliseconds()
	result := &aidata.APIInvokeResult{Status: status, Body: string(body), ElapsedMs: elapsed}
	if len(result.Body) > apiMaxResultSize {
		result.Body = result.Body[:apiMaxResultSize]
		result.Truncated = true
	}
	return result, nil
}

// sanitizeAPIPath 校验并规范化接口路径：仅 /api/ 下、无 scheme/host、GET 可达。
func sanitizeAPIPath(raw string) (string, error) {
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
	for _, prefix := range apiDenyPrefixes {
		if strings.Compare(cleaned, prefix) == 0 || strings.HasPrefix(cleaned, prefix+`/`) {
			return ``, fmt.Errorf(`接口 %s 属于受限范围（鉴权/文件/终端/备份等），不允许 AI 调用`, prefix)
		}
	}
	for _, segment := range apiDenySegments {
		for _, part := range strings.Split(parsed.Path, `/`) {
			if strings.Compare(part, segment) == 0 {
				return ``, fmt.Errorf(`接口路径包含受限段（导出/下载/私钥/终端），不允许 AI 调用`)
			}
		}
	}
	query := parsed.RawQuery
	if strings.Compare(query, ``) != 0 {
		return cleaned + `?` + query, nil
	}
	return cleaned, nil
}

// NewInvoker 把任意 http.Handler（通常是 gin 引擎）包成进程内执行器。
func NewInvoker(h http.Handler) func(r *http.Request) (int, []byte) {
	return func(r *http.Request) (int, []byte) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code, rec.Body.Bytes()
	}
}
