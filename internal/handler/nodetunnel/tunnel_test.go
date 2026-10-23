package nodetunnel

import (
	"testing"
)

// TestStrictIPFlag 来源 IP 严格模式开关：默认关闭（NAT 场景出口 IP 与登记
// 地址不同，强制比对会把合法的节点挡在门外），只有显式设为 1 才开启。
func TestStrictIPFlag(t *testing.T) {
	t.Setenv(EnvStrictIP, ``)
	if h := New(nil, nil); h.strictIP {
		t.Fatalf("未设置环境变量时严格 IP 应关闭")
	}
	t.Setenv(EnvStrictIP, `0`)
	if h := New(nil, nil); h.strictIP {
		t.Fatalf("设为 0 时严格 IP 应关闭")
	}
	t.Setenv(EnvStrictIP, ` 1 `)
	if h := New(nil, nil); !h.strictIP {
		t.Fatalf("设为 1（含空白）时严格 IP 应开启")
	}
}

// TestIPOnAllowlist IP 白名单比对：仅 IP 字面量地址可命中，域名一律拒绝。
func TestIPOnAllowlist(t *testing.T) {
	cases := []struct {
		name    string
		address string
		client  string
		want    bool
	}{
		{`IPv4 命中`, `http://10.0.0.2:12395`, `10.0.0.2`, true},
		{`IPv4 不命中`, `http://10.0.0.2:12395`, `10.0.0.3`, false},
		{`IPv6 命中`, `http://[::1]:12395`, `::1`, true},
		{`域名地址不命中（DNS 结果会漂移，不适合做白名单）`, `http://node.internal:12395`, `10.0.0.2`, false},
		{`客户端非 IP`, `http://10.0.0.2:12395`, `not-an-ip`, false},
		{`注册地址非法`, `not-a-url`, `10.0.0.2`, false},
		{`空客户端`, `http://10.0.0.2:12395`, ``, false},
	}
	for _, tc := range cases {
		if got := ipOnAllowlist(tc.address, tc.client); got != tc.want {
			t.Errorf("%s: ipOnAllowlist(%q, %q) = %v, want %v", tc.name, tc.address, tc.client, got, tc.want)
		}
	}
}
