// daemon_ipv6_test.go Docker 守护进程配置的 IPv6 字段读 / 写与校验单测。
package container

import (
	"encoding/json"
	"testing"
)

// TestReadDockerIPv6EnableFollowsIPv6 校验「enable-ipv6 缺省跟随 ipv6」。
func TestReadDockerIPv6EnableFollowsIPv6(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantV6  bool
		wantEn  bool
		wantGwy bool
	}{
		{name: `都没写`, raw: `{}`, wantV6: false, wantEn: false},
		{name: `只开 ipv6`, raw: `{"ipv6":true}`, wantV6: true, wantEn: true},
		{name: `显式关掉 enable-ipv6`, raw: `{"ipv6":true,"enable-ipv6":false}`, wantV6: true, wantEn: false},
		{name: `只写 enable-ipv6`, raw: `{"enable-ipv6":true}`, wantV6: false, wantEn: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var raw map[string]any
			if err := json.Unmarshal([]byte(tc.raw), &raw); err != nil {
				t.Fatalf("解析测试数据失败: %v", err)
			}
			cfg := &DaemonConfig{}
			readDockerIPv6(raw, cfg)
			if cfg.IPv6 != tc.wantV6 || cfg.EnableIPv6 != tc.wantEn {
				t.Fatalf("IPv6=%v EnableIPv6=%v，期望 %v / %v", cfg.IPv6, cfg.EnableIPv6, tc.wantV6, tc.wantEn)
			}
		})
	}
}

// TestWriteDockerIPv6 校验写入语义：关闭时清残留、开启时按需落字段。
func TestWriteDockerIPv6(t *testing.T) {
	// 场景一：开启 IPv6 + ip6tables + 地址池
	merged := map[string]any{}
	writeDockerIPv6(merged, &DaemonConfig{IPv6: true, EnableIPv6: true, IP6Tables: true, FixedCIDRv6: `fd00:abcd::/64`})
	if merged[`ipv6`] != true {
		t.Fatalf("应写入 ipv6=true: %+v", merged)
	}
	if _, ok := merged[`enable-ipv6`]; ok {
		t.Fatalf("enable-ipv6 与 ipv6 相同时不应重复写入: %+v", merged)
	}
	if merged[`fixed-cidr-v6`] != `fd00:abcd::/64` || merged[`ip6tables`] != true {
		t.Fatalf("地址池 / ip6tables 应写入: %+v", merged)
	}
	// 开 ip6tables 必须连带 experimental：dockerd 强制要求两者同时成立
	if merged[`experimental`] != true {
		t.Fatalf("ip6tables 开启时应连带写入 experimental: %+v", merged)
	}

	// 场景二：显式指定 enable-ipv6 与 ipv6 不同 → 单独落一行
	merged = map[string]any{}
	writeDockerIPv6(merged, &DaemonConfig{IPv6: true, EnableIPv6: false})
	if merged[`enable-ipv6`] != false {
		t.Fatalf("两值不同时应写入 enable-ipv6: %+v", merged)
	}

	// 场景三：关闭 IPv6 → 残留字段一并清掉
	merged = map[string]any{`fixed-cidr-v6`: `fd00::/64`, `ip6tables`: true, `experimental`: true}
	writeDockerIPv6(merged, &DaemonConfig{IPv6: false})
	for _, key := range []string{`fixed-cidr-v6`, `ip6tables`, `experimental`} {
		if _, ok := merged[key]; ok {
			t.Fatalf("关闭 IPv6 后 %s 应被清掉: %+v", key, merged)
		}
	}
	if merged[`ipv6`] != false {
		t.Fatalf("应写入 ipv6=false: %+v", merged)
	}
}

// TestValidateFixedCIDRv6 校验地址池：非 IPv6 或字面量非法都要拦下。
func TestValidateFixedCIDRv6(t *testing.T) {
	cases := []struct {
		name   string
		cfg    DaemonConfig
		wantOK bool
	}{
		{name: `未开启 IPv6 时不校验`, cfg: DaemonConfig{FixedCIDRv6: `garbage`}, wantOK: true},
		{name: `留空`, cfg: DaemonConfig{IPv6: true}, wantOK: true},
		{name: `合法 ULA`, cfg: DaemonConfig{IPv6: true, FixedCIDRv6: `fd00:abcd::/64`}, wantOK: true},
		{name: `IPv4 段`, cfg: DaemonConfig{IPv6: true, FixedCIDRv6: `10.0.0.0/24`}},
		{name: `缺位宽`, cfg: DaemonConfig{IPv6: true, FixedCIDRv6: `fd00:abcd::`}},
		{name: `字面量非法`, cfg: DaemonConfig{IPv6: true, FixedCIDRv6: `not-a-cidr`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.cfg
			cfg.FixedCIDRv6 = trimForTest(cfg.FixedCIDRv6)
			err := validateFixedCIDRv6(&cfg)
			if tc.wantOK && err != nil {
				t.Fatalf("期望通过，实际失败: %v", err)
			}
			if !tc.wantOK && err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
		})
	}
}

// trimForTest 模拟 UpdateDaemonConfig 入口的 TrimSpace。
func trimForTest(v string) string {
	out := v
	for len(out) > 0 && out[0] == ' ' {
		out = out[1:]
	}
	return out
}
