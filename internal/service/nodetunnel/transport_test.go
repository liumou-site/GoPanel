// transport_test.go Transport 的超时语义（隧道作为 http.RoundTripper 时，
// 主节点网关与节点通讯层都依赖「预算到了就返回」而不是挂死）。
package nodetunnel

import (
	"context"
	"net/http"
	"testing"
	"time"

	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

// TestTransportTimeout Transport.Timeout 生效：子节点不响应时请求按预算返回，
// 不会把网关的 goroutine 永久占住。
func TestTransportTimeout(t *testing.T) {
	master, child := newTunnelPair(t)
	child.SetRequestHandler(func(ctx context.Context, req *nd.Req) *nd.Resp {
		<-ctx.Done()
		return nil
	})
	tr := NewTransport(master)
	tr.Timeout = 150 * time.Millisecond
	req, err := http.NewRequest(http.MethodGet, `http://node-tunnel/api/agent/status`, nil)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	start := time.Now()
	if _, err := tr.RoundTrip(req); err == nil {
		t.Fatalf("超时应返回错误")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("超时预算应生效，实际耗时 %v", elapsed)
	}
}
