package nodegateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	nodegatewaysvc "cnb.cool/liumou178/GoPanel/internal/service/nodegateway"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
)

// newTunnelNode 造一对隧道连接并把主节点侧登记进注册表（只关心「有没有隧道」）。
func newTunnelNode(t *testing.T, uuid string) (*nodetunnelsvc.Registry, *nodetunnelsvc.Conn) {
	t.Helper()
	ready := make(chan *nodetunnelsvc.Conn, 1)
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		ready <- nodetunnelsvc.NewConn(uuid, ws)
	}))
	t.Cleanup(srv.Close)

	childWS, _, err := websocket.DefaultDialer.Dial(`ws`+strings.TrimPrefix(srv.URL, `http`), nil)
	if err != nil {
		t.Fatalf("子节点拨号失败: %v", err)
	}
	master := <-ready
	child := nodetunnelsvc.NewConn(uuid, childWS)
	reg := nodetunnelsvc.NewRegistry()
	reg.Advertise(uuid, master)
	go master.ReadLoop()
	go child.ReadLoop()
	t.Cleanup(func() {
		reg.Shutdown()
		child.Close()
	})
	return reg, child
}

// TestProxyTunnelFallbackWhenResolveFails 登记地址不可解析时隧道兜底：
//
//	直连优先语义下，先解析登记地址——本测试用空库（节点不存在），解析必然
//	失败；此时只要有活跃隧道，请求就必须照常转发。NAT 场景下登记地址往往
//	是内网 IP 甚至已失效，隧道（建立时已完成鉴权、不依赖登记地址）是唯一通路。
func TestProxyTunnelFallbackWhenResolveFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const uuid = `node-tunnel-gateway`
	reg, child := newTunnelNode(t, uuid)

	gotPath, gotQuery := make(chan string, 1), make(chan string, 1)
	child.SetRequestHandler(func(_ context.Context, req *nd.Req) *nd.Resp {
		gotPath <- req.Path
		gotQuery <- req.Query
		return &nd.Resp{
			Id:      req.Id,
			Code:    http.StatusOK,
			Headers: map[string]string{`Content-Type`: `application/json`},
			Body:    []byte(`{"code":200,"data":{"list":[]}}`),
		}
	})

	// 空库节点服务：Resolve 对任何 uuid 都失败，正好命中「解析失败 → 隧道兜底」
	h := New(nodegatewaysvc.New(hostnodesvc.New()))
	h.SetTunnels(reg)
	e := gin.New()
	h.Register(e.Group(`/api/node`))
	// 走真实 HTTP 服务：httputil.ReverseProxy 需要 ResponseWriter 支持 CloseNotify，
	// httptest.ResponseRecorder 不满足，会直接 panic
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + `/api/node/` + uuid + `/port/list?page=2&size=5`) //nolint:noctx -- 测试请求
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("经隧道转发应 200，实际 %d：%s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"code":200`) {
		t.Fatalf("响应体应来自子节点，实际 %s", body)
	}
	if path := <-gotPath; strings.Compare(path, `/api/agent/port/list`) != 0 {
		t.Fatalf("子节点侧路径应补上 agent 前缀，实际 %s", path)
	}
	if query := <-gotQuery; strings.Compare(query, `page=2&size=5`) != 0 {
		t.Fatalf("查询串应原样透传，实际 %s", query)
	}
}
