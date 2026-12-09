package proxy

import (
	"strings"
	"testing"
)

func TestConfigSyncTypeOf(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"nginx", "nginx"},
		{"openresty", "nginx"}, // 与 nginx 同格式
		{"caddy", "caddy"},
		{"", "caddy"},
		{"unknown", "caddy"},
		{"NGINX", "caddy"}, // 严格匹配
	}
	for _, tc := range cases {
		if got := configSyncTypeOf(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Errorf("configSyncTypeOf(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestStrPtr(t *testing.T) {
	p := strPtr("hello")
	if p == nil || strings.Compare(*p, "hello") != 0 {
		t.Fatalf("strPtr() = %v", p)
	}
	empty := strPtr("")
	if empty == nil || strings.Compare(*empty, "") != 0 {
		t.Fatal("空串也应返回非 nil 指针")
	}
}
