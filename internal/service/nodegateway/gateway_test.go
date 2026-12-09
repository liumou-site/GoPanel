package nodegateway

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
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
		got.token = r.Header.Get(`X-Node-API-Key`)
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

	front := newProxyFront(t, &Target{Scheme: u.Scheme, Host: u.Host, ApiKey: `gnk_node-uuid_tok-1`})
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
	if strings.Compare(got.path, `/api/agent/port/list`) != 0 {
		t.Fatalf("目标路径应为 /api/agent/port/list，实际 %q", got.path)
	}
	if strings.Compare(got.query, `a=1`) != 0 {
		t.Fatalf("查询串应保留，实际 %q", got.query)
	}
	if strings.Compare(got.token, `gnk_node-uuid_tok-1`) != 0 {
		t.Fatalf("应带上该节点专属的 X-Node-API-Key，实际 %q", got.token)
	}
	if strings.Compare(got.auth, ``) != 0 || strings.Compare(got.cookie, ``) != 0 || strings.Compare(got.entrance, ``) != 0 {
		t.Fatalf("主节点凭据不应外泄到节点: auth=%q cookie=%q entrance=%q", got.auth, got.cookie, got.entrance)
	}
	if !strings.Contains(got.forwarded, `127.0.0.1`) {
		t.Fatalf("应补 X-Forwarded-For，实际 %q", got.forwarded)
	}
}

// TestReverseProxyBackendDown 节点不可达时必须走 onError（不静默返回空响应）。
func TestReverseProxyBackendDown(t *testing.T) {
	// 127.0.0.1:1 必然不可达
	front := newProxyFront(t, &Target{Scheme: `http`, Host: `127.0.0.1:1`, ApiKey: `gnk_node-uuid_tok`})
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

// TestReverseProxyWebSocketTunnel 反代须透传 WebSocket Upgrade：
// 子节点按 X-Node-API-Key 放行并推帧，浏览器经主节点隧道收到同一帧。
// 这是「子节点 ↔ 主节点 WS 通讯」的网关侧验证——终端 / 日志流 / 指标流
// 全部依赖这条隧道，升级失败会在浏览器侧表现为「连接失败」而非可诊断的 502。
func TestReverseProxyWebSocketTunnel(t *testing.T) {
	var gotToken string
	child := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get(`X-Node-API-Key`)
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.WriteMessage(websocket.TextMessage, []byte(`hello-from-node`))
		// 读到对端数据或关闭帧后退出，避免 handler 提前返回把连接掐断
		_, _, _ = conn.ReadMessage()
	}))
	t.Cleanup(child.Close)
	u, err := url.Parse(child.URL)
	if err != nil {
		t.Fatalf("解析子节点地址失败: %v", err)
	}

	front := newProxyFront(t, &Target{Scheme: u.Scheme, Host: u.Host, ApiKey: `gnk_node-uuid_tok-ws`})
	wsURL := `ws` + strings.TrimPrefix(front.URL, `http`) + `/node-uuid/system/metrics_stream`
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("经主节点建立 WS 隧道失败: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if strings.Compare(gotToken, `gnk_node-uuid_tok-ws`) != 0 {
		t.Fatalf("子节点应收到 X-Node-API-Key，实际 %q", gotToken)
	}
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("读取子节点帧失败: %v", err)
	}
	if strings.Compare(string(msg), `hello-from-node`) != 0 {
		t.Fatalf("应原样中继子节点帧，实际 %q", string(msg))
	}
}

// TestFailoverTransportDirectFirst 直连优先语义：
// 直连成功不碰隧道；直连网络失败换隧道重放（POST 体一并重放）；
// 节点已应答（非网络失败）不换通道；两条通道都失败时合并报错。
func TestFailoverTransportDirectFirst(t *testing.T) {
	// 直连成功：隧道不应被触碰
	directOK := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})
	ft := NewFailoverTransport(directOK, failingRT(errors.New(`隧道不可用`)), nil)
	resp, err := ft.RoundTrip(httptest.NewRequest(http.MethodGet, `http://node/x`, nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("直连成功应原样返回，实际 %v / %v", resp, err)
	}

	// 直连网络失败 → 隧道重放成功，POST 体应完整重放
	var gotBody string
	tunnel := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})
	directDown := failingRT(&net.OpError{Op: `dial`, Err: errors.New(`connection refused`)})
	var fallbackErr error
	ft = NewFailoverTransport(directDown, tunnel, func(directErr error) { fallbackErr = directErr })
	req := httptest.NewRequest(http.MethodPost, `http://node/config`, strings.NewReader(`{"a":1}`))
	resp, err = ft.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("直连失败应经隧道兜底，实际 %v / %v", resp, err)
	}
	if strings.Compare(gotBody, `{"a":1}`) != 0 {
		t.Fatalf("隧道重放应携带完整请求体，实际 %q", gotBody)
	}
	if fallbackErr == nil {
		t.Fatal("兜底发生时应回调留痕")
	}

	// 节点已应答（HTTP 403）不算网络失败：不换通道
	answered := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusForbidden, Body: http.NoBody}, nil
	})
	ft = NewFailoverTransport(answered, tunnel, nil)
	resp, err = ft.RoundTrip(httptest.NewRequest(http.MethodGet, `http://node/x`, nil))
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("节点已应答应原样返回，实际 %v / %v", resp, err)
	}

	// 两条通道都失败：合并报错，能同时看到直连与隧道的原因
	ft = NewFailoverTransport(directDown, failingRT(errors.New(`隧道连接已关闭`)), nil)
	_, err = ft.RoundTrip(httptest.NewRequest(http.MethodGet, `http://node/x`, nil))
	if err == nil || !strings.Contains(err.Error(), `直连`) || !strings.Contains(err.Error(), `隧道`) {
		t.Fatalf("双通道失败应合并报错，实际 %v", err)
	}
}

// TestIsNetworkFailure 网络层失败判定：拨号类错误命中，HTTP 应答与业务错误不命中。
func TestIsNetworkFailure(t *testing.T) {
	if !IsNetworkFailure(&net.OpError{Op: `dial`, Err: errors.New(`connection refused`)}) {
		t.Fatal("拨号失败应判定为网络失败")
	}
	if !IsNetworkFailure(&url.Error{Op: `Get`, Err: &net.OpError{Op: `dial`, Err: errors.New(`no route`)}}) {
		t.Fatal("url 包装的拨号失败应判定为网络失败")
	}
	if IsNetworkFailure(context.Canceled) {
		t.Fatal("业务取消不是网络失败")
	}
}

// roundTripperFunc / failingRT 测试用传输层小工具。
func roundTripperFunc(fn func(*http.Request) (*http.Response, error)) http.RoundTripper {
	return rtFunc(fn)
}

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func failingRT(err error) http.RoundTripper {
	return rtFunc(func(*http.Request) (*http.Response, error) { return nil, err })
}

// TestTunnelProxyUsesRequestBudget 隧道反代的单请求总预算取 nodetunnel.RequestBudget
// （与子节点执行预算同源）：预算不对称曾导致「直连能过、纯隧道必挂」。
func TestTunnelProxyUsesRequestBudget(t *testing.T) {
	proxy := NewTunnelProxy(&nodetunnelsvc.Conn{}, `/proxy/sites`, func(http.ResponseWriter, *http.Request, error) {})
	tr, ok := proxy.Transport.(*nodetunnelsvc.Transport)
	if !ok {
		t.Fatalf("NewTunnelProxy 应使用隧道传输，实际 %T", proxy.Transport)
	}
	if tr.Timeout != nodetunnelsvc.RequestBudget {
		t.Fatalf("隧道预算应对齐 RequestBudget，实际 %v != %v", tr.Timeout, nodetunnelsvc.RequestBudget)
	}
}

// setSpoolLimits 单测注入小阈值（defer 还原全局默认值）。
func setSpoolLimits(t *testing.T, mem, fallback int64) {
	t.Helper()
	oldMem, oldFallback := spoolMemoryThreshold, spoolFallbackMaxBytes
	spoolMemoryThreshold, spoolFallbackMaxBytes = mem, fallback
	t.Cleanup(func() { spoolMemoryThreshold, spoolFallbackMaxBytes = oldMem, oldFallback })
}

// countSpoolFiles 统计残留的 failover 缓冲临时文件（泄漏哨兵）。
func countSpoolFiles(t *testing.T) int {
	t.Helper()
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), `gopanel-failover-*.body`))
	return len(matches)
}
