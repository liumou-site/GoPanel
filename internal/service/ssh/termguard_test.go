// termguard_test.go 宿主机终端白名单：解析、匹配与 fail-closed 语义。
package ssh

import (
	"strings"
	"testing"
)

func TestParseTerminalRule(t *testing.T) {
	cases := []struct {
		name    string
		item    string
		wantErr bool
	}{
		{`单 IPv4`, `192.168.1.10`, false},
		{`单 IPv6`, `::1`, false},
		{`IPv4 网段`, `10.0.0.0/8`, false},
		{`IPv6 网段`, `fd00::/8`, false},
		{`带空格`, ` 10.0.0.0/8 `, false},
		{`空条目`, `   `, true},
		{`非法网段`, `10.0.0.0/33`, true},
		{`非法 IP`, `999.1.2.3`, true},
		{`主机名拒绝`, `example.com`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseTerminalRule(tc.item)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseTerminalRule(%q) err = %v, wantErr = %v", tc.item, err, tc.wantErr)
			}
		})
	}
}

func TestTerminalIPAllowed(t *testing.T) {
	entries := []string{`192.168.1.10`, `10.0.0.0/8`, `fd00::/8`}
	if err := SetTerminalAllowList(entries, `config.toml`); err != nil {
		t.Fatalf("注入白名单失败: %v", err)
	}
	defer func() {
		if err := SetTerminalAllowList(nil, ``); err != nil {
			t.Fatalf("重置白名单失败: %v", err)
		}
	}()
	cases := []struct {
		ip   string
		want bool
	}{
		{`192.168.1.10`, true},  // 单 IP 命中
		{`192.168.1.11`, false}, // 单 IP 未命中
		{`10.1.2.3`, true},      // IPv4 网段命中
		{`11.0.0.1`, false},     // IPv4 网段未命中
		{`fd00::1234`, true},    // IPv6 网段命中
		{`2001:db8::1`, false},  // IPv6 网段未命中
		{``, false},             // 空来源拒绝
		{`not-an-ip`, false},    // 非法来源拒绝
	}
	for _, tc := range cases {
		if got := TerminalIPAllowed(tc.ip); got != tc.want {
			t.Errorf("TerminalIPAllowed(%q) = %v, want %v", tc.ip, got, tc.want)
		}
	}
}

// 空名单 = 拒绝所有来源（fail-closed），拒绝提示应包含配置文件路径与 [terminal] 段名。
func TestTerminalAllowListEmptyDeniesAll(t *testing.T) {
	if err := SetTerminalAllowList(nil, `/etc/gopanel/config.toml`); err != nil {
		t.Fatalf("注入空白名单失败: %v", err)
	}
	defer func() {
		_ = SetTerminalAllowList(nil, ``)
	}()
	for _, ip := range []string{`127.0.0.1`, `::1`, `192.168.1.10`} {
		if TerminalIPAllowed(ip) {
			t.Errorf("空名单时 IP %q 不应放行", ip)
		}
	}
	reason := TerminalDenyReason(`127.0.0.1`)
	for _, want := range []string{`/etc/gopanel/config.toml`, `[terminal]`, `allow_ips`} {
		if !strings.Contains(reason, want) {
			t.Errorf("拒绝提示缺少 %q: %s", want, reason)
		}
	}
}

// 名单非空但来源未命中时，拒绝提示应包含当前 IP 与配置文件路径。
func TestTerminalDenyReasonMentionsIP(t *testing.T) {
	if err := SetTerminalAllowList([]string{`10.0.0.0/8`}, `/etc/gopanel/config.toml`); err != nil {
		t.Fatalf("注入白名单失败: %v", err)
	}
	defer func() {
		_ = SetTerminalAllowList(nil, ``)
	}()
	reason := TerminalDenyReason(`192.168.1.10`)
	for _, want := range []string{`192.168.1.10`, `/etc/gopanel/config.toml`} {
		if !strings.Contains(reason, want) {
			t.Errorf("拒绝提示缺少 %q: %s", want, reason)
		}
	}
}

// 条目非法时注入报错（config.Validate 之外的兜底防线）。
func TestSetTerminalAllowListInvalidEntry(t *testing.T) {
	defer func() {
		_ = SetTerminalAllowList(nil, ``)
	}()
	if err := SetTerminalAllowList([]string{`10.0.0.0/8`, `bad-entry`}, `config.toml`); err == nil {
		t.Fatal("非法条目应返回错误")
	}
	// 注入失败后不得保留部分规则（整体替换语义）
	if TerminalIPAllowed(`10.1.2.3`) {
		t.Error("注入失败后不应残留任何规则")
	}
}
