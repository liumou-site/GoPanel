package upstream

import "testing"

func TestUpstreamApplyDefaults(t *testing.T) {
	m := &Upstream{}
	m.ApplyDefaults()
	if m.Protocol != "http" || m.Weight != 1 || m.MaxFails != 3 || m.FailTimeout != 10 ||
		m.HealthCheck != "off" || m.HealthPath != "/" || m.Status != "enabled" || m.Online != "off" {
		t.Fatalf("Upstream.ApplyDefaults() = %+v", m)
	}

	custom := &Upstream{Protocol: "https", Weight: 9, MaxFails: 8, FailTimeout: 7, HealthCheck: "on", HealthPath: "/health", Status: "disabled", Online: "on"}
	custom.ApplyDefaults()
	if custom.Protocol != "https" || custom.Weight != 9 || custom.MaxFails != 8 || custom.FailTimeout != 7 ||
		custom.HealthCheck != "on" || custom.HealthPath != "/health" || custom.Status != "disabled" || custom.Online != "on" {
		t.Fatalf("已有值被覆盖：%+v", custom)
	}
}

func TestNodeAndBindApplyDefaults(t *testing.T) {
	n := &Node{}
	n.ApplyDefaults()
	if n.Status != "enabled" || n.Online != "off" {
		t.Fatalf("Node.ApplyDefaults() = %+v", n)
	}
	b := &NodeBind{}
	b.ApplyDefaults()
	if b.Weight != 1 || b.Backup != "off" {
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
		if got := formatDial(tc.address, tc.port); got != tc.want {
			t.Errorf("formatDial(%q,%d) = %q，期望 %q", tc.address, tc.port, got, tc.want)
		}
	}
	if got := (&Node{Address: "10.0.0.1", Port: 80}).Dial(); got != "10.0.0.1:80" {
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
		if tc.got != tc.want {
			t.Errorf("TableName = %q，期望 %q", tc.got, tc.want)
		}
	}
}
