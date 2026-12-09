// daemon_status_items_text.go 文本 / 数值型配置项的生效比对。
//
// 从 daemon_status_items.go 拆出（单文件 ≤ 300 行门禁）：布尔与列表项的
// 判断是「相等还是不等」，而存储驱动 / 地址池 / ulimit / 日志这几项各有
// 自己的口径（没写算默认、引擎不上报、集合比对），放一起会互相干扰阅读。
package container

import (
	"fmt"
	"sort"
	"strings"
)

// storageDriverItem 存储驱动比对。
//
// 没写时把引擎实际的驱动显示出来即可 —— 这是「默认值」而非「不一致」，
// 而且这个默认值与文件系统绑定，用户改它之前需要先看到它是什么。
func storageDriverItem(cfg *DaemonConfig, facts daemonRuntimeFacts) ItemStatus {
	it := ItemStatus{Key: `storage-driver`, Label: labelStorageDriver, Runtime: hostText(facts.storageDriver)}
	if strings.Compare(cfg.StorageDriver, ``) == 0 {
		it.Configured = `（未配置）`
		it.Status = StatusActive
		it.Note = `daemon.json 未指定，由引擎自动选择存储驱动`
		if strings.Compare(facts.storageDriver, ``) != 0 {
			it.Note = `daemon.json 未指定，当前使用引擎自动选择的：` + facts.storageDriver
		}
		return it
	}
	it.Configured = cfg.StorageDriver
	if strings.Compare(cfg.StorageDriver, facts.storageDriver) == 0 {
		it.Status = StatusActive
		it.Note = `配置文件与运行时一致`
		return it
	}
	it.Status = StatusPendingRestart
	it.Note = fmt.Sprintf(`配置文件写的是 %s，实际生效值 %s，重启 Docker 后生效`,
		cfg.StorageDriver, facts.storageDriver)
	return it
}

// dataRootItem 数据根目录比对
func dataRootItem(cfg *DaemonConfig, facts daemonRuntimeFacts) ItemStatus {
	it := ItemStatus{Key: `data-root`, Label: labelDataRoot, Runtime: hostText(facts.dataRoot)}
	if strings.Compare(cfg.DataRoot, ``) == 0 {
		it.Configured = `（未配置）`
		it.Status = StatusActive
		it.Note = `daemon.json 未指定，使用引擎默认数据目录`
		if strings.Compare(facts.dataRoot, ``) != 0 {
			it.Note = `daemon.json 未指定，当前使用：` + facts.dataRoot
		}
		return it
	}
	it.Configured = cfg.DataRoot
	if samePath(cfg.DataRoot, facts.dataRoot) {
		it.Status = StatusActive
		it.Note = `配置文件与运行时一致`
		return it
	}
	it.Status = StatusPendingRestart
	it.Note = fmt.Sprintf(`配置文件写的是 %s，实际生效值 %s，重启 Docker 后生效`,
		cfg.DataRoot, facts.dataRoot)
	return it
}

// addressPoolItem 默认地址池 / bip 比对。
//
// 两者都配时以 bip 为准（Docker 的行为），所以「配置值」把两项一起写出来，
// 实际值取运行时网关；不一致就提示重启，不替用户猜是哪一项在起作用。
func addressPoolItem(cfg *DaemonConfig, facts daemonRuntimeFacts) ItemStatus {
	it := ItemStatus{Key: `default-address-pool`, Label: labelAddressPool}
	configured := configuredPoolText(cfg)
	runtime := runtimePoolText(facts)
	it.Configured = configured
	it.Runtime = runtime
	if strings.Compare(configured, ``) == 0 {
		it.Configured = `（未配置）`
		it.Status = StatusActive
		it.Note = `daemon.json 未指定，由 Docker 自行分配容器网络地址`
		if strings.Compare(runtime, `（未获取到）`) != 0 {
			it.Note = `daemon.json 未指定，运行时默认网桥网关：` + runtime
		}
		return it
	}
	if factsMatchesConfig(configured, runtime) {
		it.Status = StatusActive
		it.Note = `配置文件与运行时一致`
		return it
	}
	it.Status = StatusPendingRestart
	it.Note = fmt.Sprintf(`配置文件写的是 %s，实际生效值 %s，重启 Docker 后生效`, configured, runtime)
	return it
}

// configuredPoolText 地址池 / bip 的配置侧展示文本（bip 优先，与 Docker 行为一致）
func configuredPoolText(cfg *DaemonConfig) string {
	if strings.Compare(cfg.BIP, ``) != 0 {
		return cfg.BIP
	}
	if strings.Compare(cfg.DefaultAddressPool, ``) == 0 {
		return ``
	}
	if cfg.DefaultAddressPoolSize > 0 {
		return fmt.Sprintf(`%s（子网 /%d）`, cfg.DefaultAddressPool, cfg.DefaultAddressPoolSize)
	}
	return cfg.DefaultAddressPool
}

// runtimePoolText 地址池 / bip 的运行时展示文本
func runtimePoolText(facts daemonRuntimeFacts) string {
	if len(facts.addressPools) > 0 {
		return strings.Join(facts.addressPools, `, `)
	}
	if strings.Compare(facts.bip, ``) != 0 {
		return facts.bip
	}
	return `（未获取到）`
}

// factsMatchesConfig 判断地址池「配置值是否已生效」。
//
// 只做包含判断而不做严格相等：配置里可能带 `（子网 /24）` 这类说明文字，
// 运行时给的是 `base,size` 形式，抠字眼比对会把已生效的项误报成待重启。
func factsMatchesConfig(configured, runtime string) bool {
	base := configured
	if idx := strings.Index(base, `（`); idx > 0 {
		base = base[:idx]
	}
	if strings.Compare(base, ``) == 0 || strings.Compare(runtime, ``) == 0 || strings.Compare(runtime, `（未获取到）`) == 0 {
		return false
	}
	// 网关比对：`172.17.0.1/16` 与 `172.17.0.1` 是同一件事，比到地址本身即可
	if strings.Contains(base, `/`) && !strings.Contains(runtime, `/`) {
		base = base[:strings.Index(base, `/`)]
	}
	return strings.Contains(runtime, base)
}

// ulimitsItem 容器 ulimit 比对。
//
// 引擎 /info 不上报 default-ulimits（它只在创建容器时生效），因此实际值
// 取「当前默认 bridge 网络的容器运行时配置」是拿不到的 —— 这类项如实说明
// 「引擎不上报，配置值待重启校验」，不假装知道。
func ulimitsItem(cfg *DaemonConfig) ItemStatus {
	it := ItemStatus{Key: `default-ulimits`, Label: labelULimits, Runtime: `（引擎不上报）`}
	if len(cfg.DefaultULimits) == 0 {
		it.Configured = `（未配置）`
		it.Status = StatusActive
		it.Note = `daemon.json 未指定，容器使用引擎默认 ulimit`
		return it
	}
	it.Configured = formatULimits(cfg.DefaultULimits)
	it.Status = StatusActive
	it.Note = `引擎不通过 /info 上报该项：新建容器时会按此值生效，改后需重启 Docker`
	return it
}

// logOptsItem 容器默认日志配置比对。
//
// 引擎 /info 的 LoggingDriver 只说用哪个日志驱动，不说 max-size / max-file
// —— 但面板配的恰恰是容量切割参数。因此这里只对得上「是否配了日志驱动」
// 这一层，容量参数如实体现在 Note 里，避免给出一个假的「已生效」。
func logOptsItem(cfg *DaemonConfig, facts daemonRuntimeFacts) ItemStatus {
	it := ItemStatus{Key: `log-opts`, Label: labelLogOpts, Runtime: hostText(facts.logDriver)}
	configured := formatLogOpts(cfg)
	it.Configured = configured
	if strings.Compare(configured, ``) == 0 {
		it.Configured = `（未配置）`
		it.Status = StatusActive
		it.Note = `daemon.json 未指定，容器使用引擎默认日志配置`
		if strings.Compare(facts.logDriver, ``) != 0 {
			it.Note = `daemon.json 未指定，容器使用引擎默认日志配置：` + facts.logDriver
		}
		return it
	}
	it.Status = StatusActive
	it.Note = fmt.Sprintf(`日志驱动实际为 %s；容量参数（max-size / max-file）引擎不上报，新建容器按配置值生效`,
		facts.logDriver)
	return it
}

// formatLogOpts 日志配置的展示文本
func formatLogOpts(cfg *DaemonConfig) string {
	parts := []string{}
	if strings.Compare(cfg.LogMaxSize, ``) != 0 {
		parts = append(parts, `max-size=`+cfg.LogMaxSize)
	}
	if cfg.LogMaxFile > 0 {
		parts = append(parts, fmt.Sprintf(`max-file=%d`, cfg.LogMaxFile))
	}
	return strings.Join(parts, `, `)
}

// fixedCIDRv6Item IPv6 地址池比对。
//
// 这项没有运行时对照值：Docker 只在默认 bridge 网络**真的启用 IPv6** 时
// 才把地址池用上，而启用后网络的 IPv6 子网可能是 Docker 从池里切出来的、
// 不等于池本身。因此实际值只标注「已启用 / 未启用」，把池的原文放在配置值
// 一侧 —— 给出一个假的「实际值」比留白更误导。
//
// 优先级：**启动风险 > 是否生效**。配置组合本身会让 dockerd 起不来时，
// 先把这个说出来；此时「待重启」是次要的，用户真正要处理的是那份写坏的组合。
func fixedCIDRv6Item(cfg *DaemonConfig, facts daemonRuntimeFacts) ItemStatus {
	it := ItemStatus{Key: `fixed-cidr-v6`, Label: labelFixedCIDRv6}
	if strings.Compare(cfg.FixedCIDRv6, ``) == 0 {
		it.Configured = `（未配置）`
		return emptyPoolItem(it, cfg)
	}
	it.Configured = cfg.FixedCIDRv6
	if err := validateIPv6Combination(cfg); err != nil {
		it.Status = StatusPendingRestart
		it.Runtime = `配置组合会让 dockerd 拒绝启动`
		it.Note = err.Error()
		return it
	}
	if cfg.IPv6 == facts.ipv6 {
		it.Status = StatusActive
		it.Runtime = `默认网桥已按配置启用 IPv6`
		if !facts.ipv6 {
			it.Runtime = `未启用（IPv6 已关闭）`
		}
		return it
	}
	it.Status = StatusPendingRestart
	it.Runtime = `默认网桥尚未启用 IPv6`
	it.Note = `地址池需与 IPv6 开关一起生效：重启 Docker 后默认网桥才会带上 IPv6 子网`
	return it
}

// emptyPoolItem 池为空时的状态：开着 IPv6 却空池就是「重启即起不来」，
// 必须点明，不能显示成「已生效」。
func emptyPoolItem(it ItemStatus, cfg *DaemonConfig) ItemStatus {
	if cfg.IPv6 {
		it.Status = StatusPendingRestart
		it.Runtime = `配置组合会让 dockerd 拒绝启动`
		it.Note = `已开启 IPv6 但未填地址池，dockerd 会拒绝启动：请补一个 IPv6 网段（如 fd00:abcd::/64）`
		return it
	}
	it.Status = StatusActive
	it.Note = `daemon.json 未指定地址池；开启 IPv6 时需一并填写，否则 Docker 无法启动`
	return it
}

// ip6tablesItem ip6tables 与 experimental 的组合比对。
//
// 引擎 /info 不上报 ip6tables，因此这里不比对运行时值：只判「配置组合
// 是否合法」。开着 ip6tables 却没有 experimental 的组合会让 dockerd 直接
// 拒绝启动，这一条比「是否已生效」重要得多。
func ip6tablesItem(cfg *DaemonConfig) ItemStatus {
	it := ItemStatus{Key: `ip6tables`, Label: labelIP6Tables}
	if !cfg.IPv6 || !cfg.IP6Tables {
		it.Configured = boolText(cfg.IPv6 && cfg.IP6Tables)
		it.Status = StatusActive
		it.Runtime = `（引擎不上报）`
		it.Note = `未启用；启用后需同时开启试验特性`
		return it
	}
	it.Configured = `开`
	it.Runtime = `（引擎不上报）`
	if !cfg.Experimental {
		it.Status = StatusPendingRestart
		it.Note = `ip6tables 已开但未开试验特性，dockerd 会拒绝启动：请一并开启 experimental`
		return it
	}
	it.Status = StatusActive
	it.Note = `ip6tables 与试验特性已同时开启`
	return it
}

// hostText 空值统一显示为「未获取到」，避免界面上出现一片空白
func hostText(value string) string {
	if strings.Compare(value, ``) == 0 {
		return `（未获取到）`
	}
	return value
}

// formatULimits ulimit 映射的展示文本（键排序，输出稳定）
func formatULimits(limits map[string]string) string {
	keys := make([]string, 0, len(limits))
	for key := range limits {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+`=`+limits[key])
	}
	return strings.Join(parts, `, `)
}
