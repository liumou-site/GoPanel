// tunnel_test.go 隧道协议的单元测试：REST 往返、HTTP 传输、注册表生命周期。
package nodetunnel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

// newTunnelPair 建立一对内存中的隧道连接：master 端对齐主节点受理端点
// （服务端升级），child 端对齐子节点拨号客户端（共享同一条 WS 通道）。
// 两端都启动读循环，测试结束后自动关闭。
func newTunnelPair(t *testing.T) (master, child *Conn) {
	t.Helper()
	ready := make(chan struct{})
	var masterSide *Conn
	masterSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local, err := upgradeWS(w, r)
		if err != nil {
			return
		}
		masterSide = NewConn(`node-1`, local)
		close(ready)
	}))
	t.Cleanup(masterSrv.Close)

	childSide, _, err := websocket.DefaultDialer.Dial(
		`ws`+strings.TrimPrefix(masterSrv.URL, `http`)+`/tunnel`, nil)
	if err != nil {
		t.Fatalf("子节点拨号失败: %v", err)
	}
	<-ready // close 提供 happens-before：此时 masterSide 赋值可见
	master = masterSide
	child = NewConn(`node-1`, childSide)
	go master.ReadLoop()
	go child.ReadLoop()
	t.Cleanup(func() {
		master.Close()
		child.Close()
	})
	return master, child
}

// echoRequest 模拟子节点执行：返回携带方法/路径/查询串/头/体的信封。
func echoRequest(_ context.Context, req *nd.Req) *nd.Resp {
	body := `{"method":"` + req.Method + `","path":"` + req.Path + `","query":"` + req.Query +
		`","echo":"` + req.Headers["X-Echo"] + `","payload":"` + string(req.Body) + `"}`
	return &nd.Resp{
		Id:      req.Id,
		Code:    http.StatusOK,
		Headers: map[string]string{`Content-Type`: `application/json`, `X-Backend`: `node-1`},
		Body:    []byte(body),
	}
}

// TestTunnelRoundTripREST REST 往返：主节点 RoundTrip → 子节点执行 → 响应配对。
func TestTunnelRoundTripREST(t *testing.T) {
	master, child := newTunnelPair(t)
	child.SetRequestHandler(echoRequest)

	resp, err := master.RoundTrip(context.Background(), &nd.Req{
		Method:  http.MethodGet,
		Path:    `/api/agent/port/list`,
		Query:   `page=1&size=10`,
		Headers: map[string]string{`X-Echo`: `hello`},
		Body:    []byte(`payload`),
	})
	if err != nil {
		t.Fatalf("RoundTrip 失败: %v", err)
	}
	if resp.Code != http.StatusOK {
		t.Fatalf("状态码应为 200，实际 %d", resp.Code)
	}
	if strings.Compare(resp.Headers[`X-Backend`], `node-1`) != 0 {
		t.Fatalf("响应头应回传，实际 %v", resp.Headers)
	}
	out := string(resp.Body)
	for _, want := range []string{`/api/agent/port/list`, `page=1&size=10`, `hello`, `payload`} {
		if !strings.Contains(out, want) {
			t.Fatalf("响应应包含 %q，实际 %s", want, out)
		}
	}
}

// TestTunnelRoundTripTimeout 子节点不响应时 RoundTrip 必须按 ctx 超时返回，
// 不能永久挂起（主节点探测 / 网关请求的失败语义依赖这一点）。
func TestTunnelRoundTripTimeout(t *testing.T) {
	master, child := newTunnelPair(t)
	// 第一轮：子节点收到请求但不回包（模拟节点僵死）→ 必须超时
	child.SetRequestHandler(func(ctx context.Context, req *nd.Req) *nd.Resp {
		<-ctx.Done()
		return nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	if _, err := master.RoundTrip(ctx, &nd.Req{Method: http.MethodGet, Path: `/api/agent/status`}); err == nil {
		cancel()
		t.Fatalf("超时应返回错误，实际成功")
	}
	cancel()

	// 第二轮：子节点恢复正常应答，验证超时清理后的同一连接仍可用
	child.SetRequestHandler(echoRequest)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	resp, err := master.RoundTrip(ctx2, &nd.Req{Method: http.MethodGet, Path: `/api/agent/status`})
	if err != nil {
		t.Fatalf("超时清理后连接应仍可用: %v", err)
	}
	if resp == nil || resp.Code != http.StatusOK {
		t.Fatalf("第二轮回包应为 200，实际 %+v", resp)
	}
}

// TestTunnelTransportHTTP Transport 的 http.RoundTripper 语义：方法/路径/查询/
// 请求头/请求体经隧道收发，响应头与状态码完整回填。
func TestTunnelTransportHTTP(t *testing.T) {
	master, child := newTunnelPair(t)
	child.SetRequestHandler(echoRequest)

	tr := NewTransport(master)
	req, err := http.NewRequest(http.MethodPost, `http://node-tunnel/api/agent/port/add`, strings.NewReader(`body-1`))
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	req.Header.Set(`X-Echo`, `via-transport`)
	req.Header.Set(`Authorization`, `Bearer master-token`) // 会话凭据不进入隧道
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("Transport.RoundTrip 失败: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || strings.Compare(resp.Header.Get(`X-Backend`), `node-1`) != 0 {
		t.Fatalf("状态/响应头不符: %d %v", resp.StatusCode, resp.Header)
	}
	out, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(out), `body-1`) || !strings.Contains(string(out), `via-transport`) {
		t.Fatalf("请求体/请求头应原样到达子节点: %s", out)
	}
	if strings.Contains(string(out), `master-token`) {
		t.Fatalf("会话凭据不应进入隧道: %s", out)
	}
}

// TestTunnelBrokenPipeRabbitFlow 连接断开时在途请求必须立刻失败（等待方不能
// 挂到天荒地老），恢复后同一连接不可再用。
func TestTunnelConnClosedFailsPending(t *testing.T) {
	master, child := newTunnelPair(t)
	child.SetRequestHandler(func(ctx context.Context, req *nd.Req) *nd.Resp {
		<-ctx.Done()
		return nil
	})
	done := make(chan error, 1)
	go func() {
		_, err := master.RoundTrip(context.Background(), &nd.Req{Method: http.MethodGet, Path: `/api/agent/status`})
		done <- err
	}()
	time.Sleep(50 * time.Millisecond) // 等请求入在途
	child.Close()                     // 子节点侧断开 → master 读循环感知后收尾
	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("连接关闭后在途请求应失败")
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("连接关闭后在途请求应尽快失败，实际挂起")
	}
}

// TestTunnelPendingCapacity 在途请求上限：填满后立刻拒绝（errTooManyPending），
// 而不是排队等超时——过载与断线必须报成两种错误，否则日志会误导排障。
func TestTunnelPendingCapacity(t *testing.T) {
	master, child := newTunnelPair(t)
	child.SetRequestHandler(func(ctx context.Context, req *nd.Req) *nd.Resp {
		<-ctx.Done() // 只占住槽位，不回包
		return nil
	})
	var wg sync.WaitGroup
	for i := 0; i < pendingCapacity; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = master.RoundTrip(context.Background(), &nd.Req{Method: http.MethodGet, Path: `/api/agent/status`})
		}()
	}
	// 等在途槽位被占满（写锁保证可见性）
	deadline := time.Now().Add(3 * time.Second)
	for {
		master.pendMu.Lock()
		filled := len(master.pending)
		master.pendMu.Unlock()
		if filled >= pendingCapacity {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("在途请求未占满，实际 %d/%d", filled, pendingCapacity)
		}
		time.Sleep(10 * time.Millisecond)
	}
	_, err := master.RoundTrip(context.Background(), &nd.Req{Method: http.MethodGet, Path: `/api/agent/status`})
	if !errors.Is(err, errTooManyPending) {
		t.Fatalf("超限时应返回 errTooManyPending，实际 %v", err)
	}
	// 收尾：连接关闭让占位的请求立即失败，goroutine 得以退出
	master.Close()
	wg.Wait()
}

// TestTunnelEmptyHeadersDropped flatHeaders 应剔除会话凭据头。
func TestFlatHeadersDropsCredentials(t *testing.T) {
	in := http.Header{}
	in.Set(`Authorization`, `a`)
	in.Set(`Cookie`, `c`)
	in.Set(`EntranceCode`, `e`)
	in.Set(`X-Node-API-Key`, `k`) // 隧道内不再需要节点令牌
	in.Set(`Accept`, `application/json`)
	out := flatHeaders(in)
	if strings.Compare(out[`Authorization`], ``) != 0 || strings.Compare(out[`Cookie`], ``) != 0 || strings.Compare(out[`EntranceCode`], ``) != 0 || strings.Compare(out[`X-Node-API-Key`], ``) != 0 {
		t.Fatalf("凭据头应被剔除: %v", out)
	}
	if strings.Compare(out[`Accept`], `application/json`) != 0 {
		t.Fatalf("普通请求头应保留: %v", out)
	}
}

// TestRegistryLifecycle 注册表：登记 / 替换 / 移除 / 连接关闭自动清理。
func TestRegistryLifecycle(t *testing.T) {
	r := NewRegistry()
	c1 := NewConn(`n1`, nil)
	c2 := NewConn(`n1`, nil)

	if replaced := r.Advertise(`n1`, c1); replaced {
		t.Fatalf("首次登记不应是替换")
	}
	if r.Conn(`n1`) != c1 {
		t.Fatalf("登记后应能取回连接")
	}
	if !r.Connected(`n1`) {
		t.Fatalf("登记后应处于在线")
	}

	// 同节点再次登记：旧连接被关闭，注册表指向新连接
	if replaced := r.Advertise(`n1`, c2); !replaced {
		t.Fatalf("重复登记应返回替换标志")
	}
	select {
	case <-c1.Closed():
	default:
		t.Fatalf("旧连接应被新连接顶替关闭")
	}
	if r.Conn(`n1`) != c2 {
		t.Fatalf("注册表应指向新连接")
	}
	if got := r.UUIDs(); len(got) != 1 || strings.Compare(got[0], `n1`) != 0 {
		t.Fatalf("在线节点应只有 n1: %v", got)
	}

	// 显式移除
	r.Remove(`n1`)
	if r.Conn(`n1`) != nil || r.Connected(`n1`) {
		t.Fatalf("移除后应离线")
	}
	select {
	case <-c2.Closed():
	default:
		t.Fatalf("移除应关闭连接")
	}

	// 连接自行关闭（模拟断线）：注册表自动清理，且不影响新连接
	c3 := NewConn(`n1`, nil)
	_ = r.Advertise(`n1`, c3)
	c3.Close()
	if r.Conn(`n1`) != nil {
		t.Fatalf("连接关闭后注册表应自动清理")
	}
}

// TestRequestBudgetAligned 主节点网关与子节点执行预算必须同源取值：
// RequestBudget 是唯一事实来源，两侧各自引用它 —— 任一侧被改成独立字面量
// 都会重新引入「直连能过、纯隧道必挂」的通道不对称。
func TestRequestBudgetAligned(t *testing.T) {
	if requestExecTimeout != RequestBudget {
		t.Fatalf("子节点执行预算未引用 RequestBudget: %v != %v", requestExecTimeout, RequestBudget)
	}
	if RequestBudget != 120*time.Second {
		t.Fatalf("RequestBudget 应对齐主面板 WriteTimeout(120s)，实际 %v", RequestBudget)
	}
}
