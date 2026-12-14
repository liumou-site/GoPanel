package upstream

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
)

// TestProbeNodeTCP TCP 拨测：监听端口在线、未监听端口离线
func TestProbeNodeTCP(t *testing.T) {
	listener, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf("启动本地监听失败: %v", err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	up := &upstreamdata.Upstream{HealthCheck: enum.Off}

	online := probeNode(up, &upstreamdata.Node{Protocol: upstreamdata.NodeProtocolTCP, Address: `127.0.0.1`, Port: port})
	if online.Online != enum.OnlineOn || strings.Compare(online.Error, ``) != 0 {
		t.Errorf("监听端口应探测在线，实际 %+v", online)
	}

	offline := probeNode(up, &upstreamdata.Node{Protocol: upstreamdata.NodeProtocolTCP, Address: `127.0.0.1`, Port: 1})
	if len(offline.Online) != 0 || strings.Compare(offline.Error, ``) == 0 {
		t.Errorf("未监听端口应探测离线并携带原因，实际 %+v", offline)
	}

	// 地址为空 / 变量形式 dial 跳过探测（Online 为空、保留原状态）
	skip := probeNode(up, &upstreamdata.Node{Protocol: upstreamdata.NodeProtocolTCP, Address: `$DIAL`, Port: 0})
	if len(skip.Online) != 0 || strings.Compare(skip.Error, ``) == 0 {
		t.Errorf("变量 dial 应跳过探测，实际 %+v", skip)
	}
	empty := probeNode(up, &upstreamdata.Node{Protocol: upstreamdata.NodeProtocolTCP, Address: ` `, Port: 80})
	if len(empty.Online) != 0 || strings.Compare(empty.Error, ``) == 0 {
		t.Errorf("空地址应跳过探测，实际 %+v", empty)
	}
}

// TestProbeNodeHTTP 健康路径探测：HealthCheck=on 时按 HTTP 结果判定，
// 2xx 在线、5xx 离线；HealthCheck=off 时仅 TCP 拨测（服务端关闭也在线）
func TestProbeNodeHTTP(t *testing.T) {
	okServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer okServer.Close()
	badServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer badServer.Close()

	dialOf := func(server *httptest.Server) (string, int) {
		addr := server.Listener.Addr().(*net.TCPAddr)
		return `127.0.0.1`, addr.Port
	}

	host, port := dialOf(okServer)
	up := &upstreamdata.Upstream{HealthCheck: enum.On, HealthPath: `/health`}
	online := probeNode(up, &upstreamdata.Node{Protocol: upstreamdata.NodeProtocolHTTP, Address: host, Port: port})
	if online.Online != enum.OnlineOn {
		t.Errorf("HTTP 200 应探测在线，实际 %+v", online)
	}

	host, port = dialOf(badServer)
	offline := probeNode(up, &upstreamdata.Node{Protocol: upstreamdata.NodeProtocolHTTP, Address: host, Port: port})
	if len(offline.Online) != 0 || strings.Compare(offline.Error, ``) == 0 {
		t.Errorf("HTTP 500 应探测离线并携带原因，实际 %+v", offline)
	}

	// HealthCheck=off：同一台 5xx 服务器仅 TCP 拨测，仍在线
	up.HealthCheck = enum.Off
	tcpOnly := probeNode(up, &upstreamdata.Node{Protocol: upstreamdata.NodeProtocolHTTP, Address: host, Port: port})
	if tcpOnly.Online != enum.OnlineOn {
		t.Errorf("HealthCheck=off 应仅 TCP 拨测（在线），实际 %+v", tcpOnly)
	}
}

// TestProbeTimeout 探测超时截断：缺省/非法取上限、过大截断、正常值原样
func TestProbeTimeout(t *testing.T) {
	if probeTimeout(0) != probeTimeoutCap {
		t.Error("FailTimeout 缺省应取探测上限")
	}
	if probeTimeout(-5) != probeTimeoutCap {
		t.Error("FailTimeout 非法值应取探测上限")
	}
	if probeTimeout(3600) != probeTimeoutCap {
		t.Error("FailTimeout 过大应截断到上限")
	}
	if probeTimeout(2) != 2*time.Second {
		t.Error("正常 FailTimeout 应按秒生效")
	}
}
