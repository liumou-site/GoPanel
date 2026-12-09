// daemon_ipv6_fatal_test.go 「IPv6 组合会把 dockerd 写死」的拦截与放行单测。
//
// 这两条规则不是面板的偏好，而是 dockerd 启动检查的原文：
//   - ip6tables 未开 experimental → "ip6tables rules are only available if
//     experimental features are enabled"；
//   - ipv6 开着却没有 fixed-cidr-v6 → "IPv6 is enabled for the default bridge,
//     but no subnet is configured"。
//
// 一旦写进 daemon.json，重启得到的不是「没生效」而是「Docker 起不来」。
// 所以这里既校验「拦得住」，也校验「没误伤」——把合法的组合一起写进来。
package container

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestValidateIPv6CombinationFatal 三种致命组合必须被拦下。
func TestValidateIPv6CombinationFatal(t *testing.T) {
	cases := []struct {
		name string
		cfg  DaemonConfig
	}{
		{name: `ip6tables 开但 experimental 关`, cfg: DaemonConfig{IPv6: true, IP6Tables: true, FixedCIDRv6: `fd00:abcd::/64`}},
		{name: `开 IPv6 但没填地址池`, cfg: DaemonConfig{IPv6: true}},
		{name: `开 IPv6 + ip6tables，池与 experimental 都没有`, cfg: DaemonConfig{IPv6: true, IP6Tables: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.cfg
			if err := validateIPv6Combination(&cfg); err == nil {
				t.Fatalf("组合会让 dockerd 拒绝启动，必须拦下: %+v", cfg)
			}
		})
	}
}

// TestValidateIPv6CombinationPass 合法组合不能被误伤。
func TestValidateIPv6CombinationPass(t *testing.T) {
	cases := []struct {
		name string
		cfg  DaemonConfig
	}{
		{name: `没开 IPv6（残留字段不拦）`, cfg: DaemonConfig{IP6Tables: true}},
		{name: `开 IPv6 + 地址池`, cfg: DaemonConfig{IPv6: true, FixedCIDRv6: `fd00:abcd::/64`}},
		{name: `开 IPv6 + ip6tables + experimental + 地址池`, cfg: DaemonConfig{IPv6: true, IP6Tables: true, Experimental: true, FixedCIDRv6: `fd00:abcd::/64`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.cfg
			if err := validateIPv6Combination(&cfg); err != nil {
				t.Fatalf("合法组合被误拦: %v (%+v)", err, cfg)
			}
		})
	}
}

// TestValidateDaemonInputReachesIPv6 校验入口确实接上了这条规则
// （避免将来有人只改 validateDaemonInput 的调用顺序把它摘掉）。
func TestValidateDaemonInputReachesIPv6(t *testing.T) {
	cfg := DaemonConfig{IPv6: true, IP6Tables: true}
	if err := validateDaemonInput(&cfg); err == nil {
		t.Fatal("validateDaemonInput 未拦下致命 IPv6 组合")
	}
}

// TestWriteDockerIPv6KeepsStartable 写入结果必须能被 dockerd 接受：
// 开 ip6tables 时文件里一定有 experimental。
func TestWriteDockerIPv6KeepsStartable(t *testing.T) {
	merged := map[string]any{}
	writeDockerIPv6(merged, &DaemonConfig{IPv6: true, EnableIPv6: true, IP6Tables: true, FixedCIDRv6: `fd00:abcd::/64`})
	out, err := json.Marshal(merged)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	if got[`experimental`] != true {
		t.Fatalf("开 ip6tables 时 experimental 必须一并落盘: %s", out)
	}
}

// TestFixedCIDRv6ItemFlagsFatalCombo 界面状态必须把致命组合标出来
// （空池 + 开 IPv6 不能显示成「已生效」）。
func TestFixedCIDRv6ItemFlagsFatalCombo(t *testing.T) {
	cfg := &DaemonConfig{IPv6: true}
	it := fixedCIDRv6Item(cfg, daemonRuntimeFacts{available: true})
	if strings.Compare(it.Status, StatusPendingRestart) != 0 {
		t.Fatalf("开 IPv6 却空池应提示待处理，实际 %s", it.Status)
	}
	if strings.Compare(it.Note, ``) == 0 {
		t.Fatal("应给出可执行的说明（补地址池）")
	}
}

// TestIP6TablesItemFlagsMissingExperimental ip6tables 与 experimental 的组合要在界面上说明
func TestIP6TablesItemFlagsMissingExperimental(t *testing.T) {
	fatal := ip6tablesItem(&DaemonConfig{IPv6: true, IP6Tables: true})
	if strings.Compare(fatal.Status, StatusPendingRestart) != 0 || strings.Compare(fatal.Note, ``) == 0 {
		t.Fatalf("缺 experimental 的 ip6tables 应提示风险: %+v", fatal)
	}
	ok := ip6tablesItem(&DaemonConfig{IPv6: true, IP6Tables: true, Experimental: true})
	if strings.Compare(ok.Status, StatusActive) != 0 {
		t.Fatalf("两者同时开启应为已生效: %+v", ok)
	}
}
