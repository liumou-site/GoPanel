package nodegateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// newProxyFront 起一个真实 HTTP 前置服务，把 /:id/*path 交给反代处理。
//
// 必须用真实 HTTP 服务而不是 httptest.ResponseRecorder：gin 的 responseWriter
// 实现了 http.CloseNotifier，其 CloseNotify 对底层 ResponseWriter 做裸类型断言，
// 而 ResponseRecorder 没有该接口 —— 且 httptest.NewRequest 的 Context 无 Done 通道，
// 会让 httputil.ReverseProxy 走到 CloseNotifier 分支并 panic。
// 真实服务请求的 Context 带取消信号，这条路不会触发。
func newProxyFront(t *testing.T, target *Target) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Any(`/:id/*path`, func(c *gin.Context) {
		proxy := NewReverseProxy(target, c.Param(`path`), func(w http.ResponseWriter, _ *http.Request, perr error) {
			http.Error(w, `节点不可达：`+perr.Error(), http.StatusBadGateway)
		})
		proxy.ServeHTTP(c.Writer, c.Request)
	})
	front := httptest.NewServer(e)
	t.Cleanup(front.Close)
	return front
}

// TestReverseProxyRewritesRequest 反代改写契约：
// 路径改写为 /api/agent<agentPath>、带上 X-Node-Token、剥离主节点凭据、保留查询串。
func TestReverseProxyRewritesRequest(t *testing.T) {
	var got struct {
		path, query, token, auth, cookie, entrance, forwarded string
	}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.path = r.URL.Path
		got.query = r.URL.RawQuery
		got.token = r.Header.Get(`X-Node-Token`)
		got.auth = r.Header.Get(`Authorization`)
		got.cookie = r.Header.Get(`Cookie`)
		got.entrance = r.Header.Get(`EntranceCode`)
		got.forwarded = r.Header.Get(`X-Forwarded-For`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":200}`))
	}))
	t.Cleanup(backend.Close)
	u, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatalf("解析后端地址失败: %v", err)
	}

	front := newProxyFront(t, &Target{Scheme: u.Scheme, Host: u.Host, Token: `tok-1`})
	req, err := http.NewRequest(http.MethodGet, front.URL+`/node-uuid/port/list?a=1`, nil)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	req.Header.Set(`Authorization`, `Bearer master-session`)
	req.Header.Set(`Cookie`, `session=master`)
	req.Header.Set(`EntranceCode`, `bWFzdGVy`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("代理应 200，实际 %d: %s", resp.StatusCode, string(body))
	}
	if got.path != `/api/agent/port/list` {
		t.Fatalf("目标路径应为 /api/agent/port/list，实际 %q", got.path)
	}
	if got.query != `a=1` {
		t.Fatalf("查询串应保留，实际 %q", got.query)
	}
	if got.token != `tok-1` {
		t.Fatalf("应带上 X-Node-Token，实际 %q", got.token)
	}
	if got.auth != `` || got.cookie != `` || got.entrance != `` {
		t.Fatalf("主节点凭据不应外泄到节点: auth=%q cookie=%q entrance=%q", got.auth, got.cookie, got.entrance)
	}
	if !strings.Contains(got.forwarded, `127.0.0.1`) {
		t.Fatalf("应补 X-Forwarded-For，实际 %q", got.forwarded)
	}
}

// TestReverseProxyBackendDown 节点不可达时必须走 onError（不静默返回空响应）。
func TestReverseProxyBackendDown(t *testing.T) {
	// 127.0.0.1:1 必然不可达
	front := newProxyFront(t, &Target{Scheme: `http`, Host: `127.0.0.1:1`, Token: `tok`})
	resp, err := http.Get(front.URL + `/u/proxy/sites`)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("不可达应 502，实际 %d: %s", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), `节点不可达`) {
		t.Fatalf("应回传 onError 文案，实际 %s", string(body))
	}
}
