// host_allowlist_test.go 访问 URL 白名单核心逻辑测试。
package hostallowlist

import (
	"strings"
	"testing"
)

func TestNormalizeHost(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{`gopanel.xx.com`, `gopanel.xx.com`, true},
		{`GoPanel.XX.COM`, `gopanel.xx.com`, true},
		{`https://gopanel.xx.com`, `gopanel.xx.com`, true},
		{`http://gopanel.xx.com:12395`, `gopanel.xx.com`, true},
		{`gopanel.xx.com:8080/admin`, `gopanel.xx.com`, true},
		{`gopanel.xx.com.`, `gopanel.xx.com`, true},
		{`  gopanel.xx.com  `, `gopanel.xx.com`, true},
		{`127.0.0.1:12395`, `127.0.0.1`, true},
		{`[::1]:12395`, `::1`, true},
		{`::1`, `::1`, true},
		{`*.xx.com`, `*.xx.com`, true},
		{`a*.xx.com`, ``, false}, // 通配只允许整体前缀
		{``, ``, false},          // 空
		{`/`, ``, false},         // 只有路径
		{`https:///`, ``, false}, // 协议后无主机
	}
	for _, tc := range cases {
		got, ok := NormalizeHost(tc.in)
		if ok != tc.ok || strings.Compare(got, tc.want) != 0 {
			t.Errorf("NormalizeHost(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestAllowedLoopbackAlwaysPass(t *testing.T) {
	// 白名单启用且不含回环时，回环地址仍必须放行
	cfg := Config{Enabled: true, Hosts: []string{`gopanel.xx.com`}}
	for _, h := range []string{
		`127.0.0.1:12395`,
		`127.0.0.2`,
		`localhost:12395`,
		`localhost`,
		`::1`,
		`[::1]:12395`,
	} {
		if !allowed(h, cfg) {
			t.Errorf("回环地址 %q 应恒放行", h)
		}
	}
}

func TestAllowedWhitelist(t *testing.T) {
	cfg := Config{Enabled: true, Hosts: []string{`gopanel.xx.com`, `*.sub.xx.com`}}
	allow := []string{
		`gopanel.xx.com`,
		`gopanel.xx.com:12395`,
		`GoPanel.XX.Com`,
		`a.sub.xx.com:8080`,
		`deep.b.sub.xx.com`,
	}
	deny := []string{
		`www.gopanel.xx.com`, // 无通配不匹配子域
		`sub.xx.com`,
		`xx.com`,
		`1.2.3.4`,
		`192.168.1.5:12395`,
		`other.com`,
	}
	for _, h := range allow {
		if !allowed(h, cfg) {
			t.Errorf("白名单内 %q 应放行", h)
		}
	}
	for _, h := range deny {
		if allowed(h, cfg) {
			t.Errorf("白名单外 %q 应拒绝", h)
		}
	}
}

func TestAllowedDisabled(t *testing.T) {
	cfg := Config{Enabled: false, Hosts: []string{`gopanel.xx.com`}}
	for _, h := range []string{`1.2.3.4`, `anything.example.com`, `127.0.0.1`} {
		if !allowed(h, cfg) {
			t.Errorf("未启用时 %q 应放行", h)
		}
	}
}

func TestAllowedInvalidHostDenied(t *testing.T) {
	cfg := Config{Enabled: true, Hosts: []string{`gopanel.xx.com`}}
	if allowed(``, cfg) {
		t.Error("空 Host 应拒绝")
	}
}

func TestNormalizeEntries(t *testing.T) {
	entries, err := normalizeEntries([]string{
		`https://gopanel.xx.com:443/admin`,
		`gopanel.xx.com`,
		`  www.yy.com  `,
		`not*a.host`,
		``,
	})
	if err != nil {
		t.Fatalf("normalizeEntries 不应报错: %v", err)
	}
	want := []string{`gopanel.xx.com`, `www.yy.com`}
	if len(entries) != len(want) {
		t.Fatalf("normalizeEntries = %v, want %v", entries, want)
	}
	for i := range want {
		if strings.Compare(entries[i], want[i]) != 0 {
			t.Errorf("normalizeEntries[%d] = %q, want %q", i, entries[i], want[i])
		}
	}
}

func TestNormalizeEntriesAllInvalid(t *testing.T) {
	if _, err := normalizeEntries([]string{``, `bad*host`, `//`}); err != ErrNoValidHost {
		t.Errorf("全部非法时应返回 ErrNoValidHost，实际 %v", err)
	}
	// 空列表允许（关闭开关时提交空列表）
	if _, err := normalizeEntries([]string{}); err != nil {
		t.Errorf("空列表不应报错: %v", err)
	}
}
