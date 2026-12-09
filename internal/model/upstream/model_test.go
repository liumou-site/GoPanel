package upstream

import (
	"strings"
	"testing"
)

func TestUpstreamApplyDefaults(t *testing.T) {
	m := &Upstream{}
	m.ApplyDefaults()
	if strings.Compare(m.Protocol, "http") != 0 || m.Weight != 1 || m.MaxFails != 3 || m.FailTimeout != 10 ||
		strings.Compare(m.HealthCheck, "off") != 0 || strings.Compare(m.HealthPath, "/") != 0 || strings.Compare(m.Status, "enabled") != 0 || strings.Compare(m.Online, "off") != 0 {
		t.Fatalf("Upstream.ApplyDefaults() = %+v", m)
	}

	custom := &Upstream{Protocol: "https", Weight: 9, MaxFails: 8, FailTimeout: 7, HealthCheck: "on", HealthPath: "/health", Status: "disabled", Online: "on"}
	custom.ApplyDefaults()
	if strings.Compare(custom.Protocol, "https") != 0 || custom.Weight != 9 || custom.MaxFails != 8 || custom.FailTimeout != 7 ||
		strings.Compare(custom.HealthCheck, "on") != 0 || strings.Compare(custom.HealthPath, "/health") != 0 || strings.Compare(custom.Status, "disabled") != 0 || strings.Compare(custom.Online, "on") != 0 {
		t.Fatalf("已有值被覆盖：%+v", custom)
	}
}

func TestNodeAndBindApplyDefaults(t *testing.T) {
	n := &Node{}
	n.ApplyDefaults()
	if strings.Compare(n.Status, "enabled") != 0 || strings.Compare(n.Online, "off") != 0 {
		t.Fatalf("Node.ApplyDefaults() = %+v", n)
	}
	b := &NodeBind{}
	b.ApplyDefaults()
	if b.Weight != 1 || strings.Compare(b.Backup, "off") != 0 {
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
