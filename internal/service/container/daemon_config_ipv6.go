// daemon_config_ipv6.go daemon.json 的 IPv6 字段读写。
//
// 从 daemon_config.go 拆出（单文件 ≤ 300 行门禁）。这组字段与其余配置项的
// 区别在于**彼此联动**：`enable-ipv6` 缺省跟随 `ipv6`，「关闭 IPv6 要清掉
// 地址池与 ip6tables」。读与写各成一处，改联动规则时不必翻整份配置文件。
package container

import "strings"

// readDockerIPv6 读 daemon.json 里的 IPv6 相关字段。
//
// `enable-ipv6` 缺省时跟随 `ipv6`：Docker 自身的默认行为就是这样，面板不对
// 「文件里没写」这件事擅自解释成「关闭」。
func readDockerIPv6(rawMap map[string]any, cfg *DaemonConfig) {
	if v, ok := rawMap[`ipv6`].(bool); ok {
		cfg.IPv6 = v
	}
	cfg.EnableIPv6 = cfg.IPv6
	if v, ok := rawMap[`enable-ipv6`].(bool); ok {
		cfg.EnableIPv6 = v
	}
	if v, ok := rawMap[`ip6tables`].(bool); ok {
		cfg.IP6Tables = v
	}
	if v, ok := rawMap[`fixed-cidr-v6`].(string); ok {
		cfg.FixedCIDRv6 = v
	}
	if v, ok := rawMap[`experimental`].(bool); ok {
		cfg.Experimental = v
	}
}

// writeDockerIPv6 把 IPv6 相关字段合并进 daemon.json。
//
// 三处取舍：
//   - `enable-ipv6` 是选项、也是「没说就跟随 ipv6」的字段：值不同的才写，
//     相同就删掉，免得多出一行与 ipv6 重复且可能被改歪的配置；
//   - 关闭 IPv6 时把 `fixed-cidr-v6` / `ip6tables` 一并清掉（留着等于残留一条
//     指向已关闭能力的地址池，重启时 Docker 是否报错要看版本）；
//   - 开 `ip6tables` 时**连带写 `experimental`**：dockerd 启动时强制要求这两者
//     同时成立，写单条会直接让 Docker 起不来；
//   - `fixed-cidr-v6` 必须是 IPv6 CIDR。写错会让 Docker 直接起不来，
//     这是 daemon.json 里少数「写错就整机容器全停」的字段，值得在这里拦一道。
func writeDockerIPv6(merged map[string]any, in *DaemonConfig) {
	merged[`ipv6`] = in.IPv6
	if in.EnableIPv6 == in.IPv6 {
		delete(merged, `enable-ipv6`)
	} else {
		merged[`enable-ipv6`] = in.EnableIPv6
	}
	if !in.IPv6 {
		delete(merged, `fixed-cidr-v6`)
		delete(merged, `ip6tables`)
	} else {
		if strings.Compare(in.FixedCIDRv6, ``) != 0 {
			merged[`fixed-cidr-v6`] = in.FixedCIDRv6
		} else {
			delete(merged, `fixed-cidr-v6`)
		}
		if in.IP6Tables {
			merged[`ip6tables`] = true
		} else {
			delete(merged, `ip6tables`)
		}
	}
	// 开了 ip6tables 就必须带 experimental：dockerd 的启动检查要求如此
	// （见 validateIPv6Combination），落到文件里不能两条只写一条。
	if in.Experimental || (in.IPv6 && in.IP6Tables) {
		merged[`experimental`] = true
	} else {
		delete(merged, `experimental`)
	}
}
