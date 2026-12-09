package container

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
)

// TestParseComposePorts 解析宿主机映射端口：只挑 TCP 固定映射，UDP / 随机 / 区间过滤掉。
// 解析阶段不猜协议（统一占位 http），真实协议由 probePortScheme 实测决定。
func TestParseComposePorts(t *testing.T) {
	content := `
services:
  web:
    image: nginx
    ports:
      - "8080:80"
      - "443:443"
      - "53:53/udp"
      - "9000"
      - "3000-3005:3000-3000"
  app:
    image: app
    ports:
      - target: 12368
        published: 12368
        protocol: tcp
  db:
    image: mysql
    ports:
      - "127.0.0.1:3306:3306"
`
	got := parseComposePorts(content, map[string]string{})
	want := map[int]ComposePortLink{
		8080:  {Service: "web", HostPort: 8080, TargetPort: 80, Type: "http"},
		443:   {Service: "web", HostPort: 443, TargetPort: 443, Type: "http"},
		12368: {Service: "app", HostPort: 12368, TargetPort: 12368, Type: "http"},
		3306:  {Service: "db", HostPort: 3306, TargetPort: 3306, Type: "http"},
	}
	if len(got) != len(want) {
		t.Fatalf(`解析结果数量不符：%+v`, got)
	}
	ports := make([]int, 0, len(got))
	for _, l := range got {
		ports = append(ports, l.HostPort)
		w, ok := want[l.HostPort]
		if !ok {
			t.Errorf(`意外端口 %d`, l.HostPort)
			continue
		}
		if l != w {
			t.Errorf(`端口 %d：got %+v，want %+v`, l.HostPort, l, w)
		}
	}
	sort.Ints(ports)
}

// TestProbePortScheme 用真实本地服务器验证协议探测：TLS 判 https，明文 HTTP 判 http，未监听端口丢弃。
func TestProbePortScheme(t *testing.T) {
	// 明文 HTTP
	httpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer httpSrv.Close()
	httpPort := portFromAddr(t, httpSrv.Listener.Addr())
	if got := probePortScheme(`127.0.0.1`, httpPort); strings.Compare(got, `http`) != 0 {
		t.Errorf(`明文端口 %d：got %q，want http`, httpPort, got)
	}

	// TLS（自签证书）
	httpsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer httpsSrv.Close()
	httpsPort := portFromAddr(t, httpsSrv.Listener.Addr())
	if got := probePortScheme(`127.0.0.1`, httpsPort); strings.Compare(got, `https`) != 0 {
		t.Errorf(`TLS 端口 %d：got %q，want https`, httpsPort, got)
	}

	// 未监听端口应丢弃（不展示死链）
	ln, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatal(err)
	}
	closedPort := portFromAddr(t, ln.Addr())
	_ = ln.Close()
	if got := probePortScheme(`127.0.0.1`, closedPort); strings.Compare(got, ``) != 0 {
		t.Errorf(`未监听端口 %d：got %q，want 空`, closedPort, got)
	}
}

func portFromAddr(t *testing.T, addr net.Addr) int {
	t.Helper()
	_, portStr, err := net.SplitHostPort(addr.String())
	if err != nil {
		t.Fatal(err)
	}
	var p int
	if _, err := fmt.Sscanf(portStr, `%d`, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestParseComposePortsEnv 变量插值后再解析（${SERVER_PORT:-12368}:12368）。
func TestParseComposePortsEnv(t *testing.T) {
	content := `
services:
  bastionhost:
    image: img
    ports:
      - "${SERVER_PORT:-12368}:12368"
`
	got := parseComposePorts(content, map[string]string{"SERVER_PORT": "22000"})
	if len(got) != 1 || got[0].HostPort != 22000 || got[0].TargetPort != 12368 {
		t.Fatalf(`.env 插值解析不符：%+v`, got)
	}
	// .env 未提供时回退默认值
	got = parseComposePorts(content, nil)
	if len(got) != 1 || got[0].HostPort != 12368 {
		t.Fatalf(`默认值回退不符：%+v`, got)
	}
}
