package upstream

import (
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
)

func TestUpstreamApplyDefaults(t *testing.T) {
	m := &Upstream{}
	m.ApplyDefaults()
	if m.Weight != 1 || m.MaxFails != 3 || m.FailTimeout != 10 ||
		m.HealthCheck != enum.Off || strings.Compare(m.HealthPath, "/") != 0 || m.Status != enum.Enabled || m.Online != enum.OnlineOff {
		t.Fatalf("Upstream.ApplyDefaults() = %+v", m)
	}

	custom := &Upstream{Weight: 9, MaxFails: 8, FailTimeout: 7, HealthCheck: enum.On, HealthPath: "/health", Status: enum.Disabled, Online: enum.OnlineOn}
	custom.ApplyDefaults()
	if custom.Weight != 9 || custom.MaxFails != 8 || custom.FailTimeout != 7 ||
		custom.HealthCheck != enum.On || strings.Compare(custom.HealthPath, "/health") != 0 || custom.Status != enum.Disabled || custom.Online != enum.OnlineOn {
		t.Fatalf("已有值被覆盖：%+v", custom)
	}
}

func TestNodeAndBindApplyDefaults(t *testing.T) {
	n := &Node{}
	n.ApplyDefaults()
	if n.Protocol != NodeProtocolHTTP || n.Status != enum.Enabled || n.Online != enum.OnlineOff {
		t.Fatalf("Node.ApplyDefaults() = %+v", n)
	}
	custom := &Node{Protocol: NodeProtocolHTTPS}
	custom.ApplyDefaults()
	if custom.Protocol != NodeProtocolHTTPS {
		t.Fatalf("Node.ApplyDefaults() 覆盖协议：%+v", custom)
	}
	b := &NodeBind{}
	b.ApplyDefaults()
	if b.Weight != 1 || b.Backup != enum.Off {
		t.Fatalf("NodeBind.ApplyDefaults() = %+v", b)
	}
}

func TestFormatDial(t *testing.T) {
	cases := []struct {
		address string
		port    int
		want    string
	}{
		{"", 8080, ""},
		{"   ", 8080, ""},
		{"192.168.1.1", 8080, "192.168.1.1:8080"},
		{"  a.example.com ", 443, "a.example.com:443"},
		{"192.168.1.1:9000", 8080, "192.168.1.1:9000"}, // 已带端口原样返回
		{"unix:/var/run/x.sock", 8080, "unix:/var/run/x.sock"},
		{"$UPSTREAM_VAR", 8080, "$UPSTREAM_VAR"},
		{"a.example.com", 0, "a.example.com"}, // 端口无效时只返回地址
		{"::1", 8080, "[::1]:8080"},           // IPv6 自动加方括号
	}
	for _, tc := range cases {
		if got := formatDial(tc.address, tc.port); strings.Compare(got, tc.want) != 0 {
			t.Errorf("formatDial(%q,%d) = %q，期望 %q", tc.address, tc.port, got, tc.want)
		}
	}
	if got := (&Node{Address: "10.0.0.1", Port: 80}).Dial(); strings.Compare(got, "10.0.0.1:80") != 0 {
		t.Fatalf("Node.Dial() = %q", got)
	}
}

func TestTableNames(t *testing.T) {
	cases := []struct {
		got  string
		want string
	}{
		{(Upstream{}).TableName(), "upstream"},
		{(Node{}).TableName(), "upstream_node"},
		{(NodeBind{}).TableName(), "upstream_node_bind"},
	}
	for _, tc := range cases {
		if strings.Compare(tc.got, tc.want) != 0 {
			t.Errorf("TableName = %q，期望 %q", tc.got, tc.want)
		}
	}
}
