// main_test.go 统计端入口传参解析测试（parseArgs 位于本包 main.go）。
package main

import (
	"strings"
	"testing"
)

// TestNormalizeArgs 单横线长选项必须归一为双横线（pflag 会把 -config 拆成
// shorthand 簇）；-c shorthand 与未知参数保持原样。
func TestNormalizeArgs(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"等号形式", []string{"-c=config/a.toml"}, []string{"-c=config/a.toml"}},
		{"长名等号", []string{"-config=/etc/g.toml"}, []string{"--config=/etc/g.toml"}},
		{"长名裸写", []string{"-version"}, []string{"--version"}},
		{"help", []string{"-help"}, []string{"--help"}},
		{"双横线不动", []string{"--config=x"}, []string{"--config=x"}},
		{"未知单横线不动", []string{"-foo=1"}, []string{"-foo=1"}},
	}
	for _, c := range cases {
		got := normalizeArgs(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("%s: normalizeArgs(%v) = %v, want %v", c.name, c.in, got, c.want)
		}
		for i := range got {
			if strings.Compare(got[i], c.want[i]) != 0 {
				t.Fatalf("%s: normalizeArgs(%v) = %v, want %v", c.name, c.in, got, c.want)
			}
		}
	}
}

// TestParseArgsStatistics 解析结果与容忍行为：未知参数不阻断，配置路径取值正确。
func TestParseArgsStatistics(t *testing.T) {
	fs := newFlagSet()
	opts := parseArgs(fs, []string{"-c=config/a.toml", "--foo=bar"})
	if strings.Compare(opts.ConfigPath, "config/a.toml") != 0 {
		t.Fatalf("ConfigPath = %q, want config/a.toml", opts.ConfigPath)
	}

	fs = newFlagSet()
	opts = parseArgs(fs, []string{"-config=/etc/gopanel/b.toml"})
	if strings.Compare(opts.ConfigPath, "/etc/gopanel/b.toml") != 0 {
		t.Fatalf("单横线长名应归一生效: %q", opts.ConfigPath)
	}

	// 未知 flag 容忍：不报错、不影响已解析参数
	fs = newFlagSet()
	opts = parseArgs(fs, []string{"-c=a.toml", "--unknown=1"})
	if strings.Compare(opts.ConfigPath, "a.toml") != 0 {
		t.Fatalf("未知参数不应影响解析: %q", opts.ConfigPath)
	}
}

// TestEnvTruthy 布尔环境变量解析（1/true/yes/on 为真，其它为假）。
func TestEnvTruthy(t *testing.T) {
	for _, v := range []string{`1`, `true`, `TRUE`, ` yes `, `on`} {
		t.Setenv(`GOPANEL_TEST_TRUTHY`, v)
		if !envTruthy(`GOPANEL_TEST_TRUTHY`) {
			t.Errorf("%q 应判为真", v)
		}
	}
	for _, v := range []string{``, `0`, `false`, `no`, `off`, `abc`} {
		t.Setenv(`GOPANEL_TEST_TRUTHY`, v)
		if envTruthy(`GOPANEL_TEST_TRUTHY`) {
			t.Errorf("%q 应判为假", v)
		}
	}
}
