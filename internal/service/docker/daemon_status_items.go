// daemon_status_items.go 逐项比对「daemon.json 写了什么」与「引擎实际用什么」。
//
// 每一项都给出配置值与实际值两个文本，界面并排显示。判断口径分三类：
//
//   - 布尔项（iptables / live-restore / ipv6 / experimental）：值不同即「待重启」；
//   - 文本项（cgroup-driver / data-root / storage-driver / bip）：配置为空时
//     不算不一致 —— 没写就是「用默认」，默认值本身写在 Note 里给用户看；
//   - 列表项（registry-mirrors / default-ulimits）：展开比对，顺序不作要求
//     （镜像加速的顺序不影响行为，因顺序不同就报「未生效」是误报）。
//
// 引擎不可用时所有项记 unknown：不知道事实就无从判断，不能默认「已生效」。
package docker

import (
	"fmt"

	daemondata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/docker"
)

// 配置项的中文名（界面直接呈现，前端不再维护第二份对照表）
const (
	labelIptables        = `iptables 规则`
	labelFixedCIDRv6     = `IPv6 地址池`
	labelIP6Tables       = `ip6tables`
	labelLiveRestore     = `Live Restore`
	labelCgroupDriver    = `Cgroup Driver`
	labelDataRoot        = `数据根目录`
	labelRegistryMirrors = `镜像加速`
	labelStorageDriver   = `存储驱动`
	labelBIP             = `默认网桥地址（bip）`
	labelAddressPool     = `默认地址池`
	labelULimits         = `容器 ulimit`
	labelLogOpts         = `容器日志`
	labelIPv6            = `启用 IPv6`
	labelExperimental    = `试验特性`
)

// buildDaemonStatusItems 逐项比对「配置意图」与「运行时事实」，产出状态列表。
//
// 配置读不到（cfg=nil）时全部记 unknown：不知道意图就无从判断是否生效。
func buildDaemonStatusItems(cfg *DaemonConfig, facts daemonRuntimeFacts) []ItemStatus {
	if cfg == nil {
		return unknownItems(`无法读取 daemon.json，无法判断配置是否生效`)
	}
	items := []ItemStatus{
		registryMirrorsItem(cfg, facts),
		cgroupItem(cfg, facts),
		boolItem(daemondata.BoolItemParams{
			Key: `live-restore`, Label: labelLiveRestore,
			Configured: cfg.LiveRestore, Runtime: facts.liveRestore,
			Note: `守护进程崩溃 / 重启时保留运行中的容器`,
		}),
		boolItem(daemondata.BoolItemParams{
			Key: `iptables`, Label: labelIptables,
			Configured: cfg.Iptables, Runtime: facts.iptables,
			Note: `是否自动下发容器网络的防火墙规则`,
		}),
		boolItem(daemondata.BoolItemParams{
			Key: `ipv6`, Label: labelIPv6,
			Configured: cfg.IPv6, Runtime: facts.ipv6,
			Note: `守护进程层启用 IPv6（新建网络才能启用 IPv6 地址族）`,
		}),
		fixedCIDRv6Item(cfg, facts),
		ip6tablesItem(cfg),
		boolItem(daemondata.BoolItemParams{
			Key: `experimental`, Label: labelExperimental,
			Configured: cfg.Experimental, Runtime: facts.experimental,
			Note: `开启试验特性（部分 IPv6 能力依赖它）`,
		}),
		storageDriverItem(cfg, facts),
		dataRootItem(cfg, facts),
		addressPoolItem(cfg, facts),
		ulimitsItem(cfg, facts),
		logOptsItem(cfg, facts),
	}
	return annotateWhenUnavailable(items, facts)
}

// unknownItems 引擎不可用时的占位状态列表：列出配置项名，值留空等界面提示。
func unknownItems(note string) []ItemStatus {
	keys := []string{
		`registry-mirrors`, `cgroup-driver`, `live-restore`, `iptables`,
		`ipv6`, `fixed-cidr-v6`, `ip6tables`, `experimental`, `storage-driver`, `data-root`,
		`default-address-pool`, `default-ulimits`, `log-opts`,
	}
	items := make([]ItemStatus, 0, len(keys))
	for _, key := range keys {
		items = append(items, ItemStatus{Key: key, Label: labelOf(key), Status: StatusUnknown, Note: note})
	}
	return items
}

// labelOf 配置项标识 → 中文名（unknownItems 用，避免再列一遍对照表）
func labelOf(key string) string {
	labels := map[string]string{
		`registry-mirrors`:     labelRegistryMirrors,
		`cgroup-driver`:        labelCgroupDriver,
		`live-restore`:         labelLiveRestore,
		`iptables`:             labelIptables,
		`ipv6`:                 labelIPv6,
		`fixed-cidr-v6`:        labelFixedCIDRv6,
		`ip6tables`:            labelIP6Tables,
		`experimental`:         labelExperimental,
		`storage-driver`:       labelStorageDriver,
		`data-root`:            labelDataRoot,
		`default-address-pool`: labelAddressPool,
		`default-ulimits`:      labelULimits,
		`log-opts`:             labelLogOpts,
		`bip`:                  labelBIP,
	}
	if label, ok := labels[key]; ok {
		return label
	}
	return key
}

// annotateWhenUnavailable 引擎读不到时把每项标成 unknown（值保留配置侧，便于对照）
func annotateWhenUnavailable(items []ItemStatus, facts daemonRuntimeFacts) []ItemStatus {
	if facts.available {
		return items
	}
	for i := range items {
		items[i].Status = StatusUnknown
		items[i].Runtime = ``
		items[i].Note = `Docker 引擎未就绪，无法获取实际生效值`
	}
	return items
}

// boolItem 布尔型配置项的状态比对（iptables / live-restore / ipv6 / experimental）
func boolItem(p daemondata.BoolItemParams) ItemStatus {
	it := ItemStatus{Key: p.Key, Label: p.Label, Configured: boolText(p.Configured), Runtime: boolText(p.Runtime)}
	if p.Configured == p.Runtime {
		it.Status = StatusActive
		it.Note = p.Note
		return it
	}
	it.Status = StatusPendingRestart
	it.Note = fmt.Sprintf(`%s；实际生效值 %s，重启 Docker 后生效`, p.Note, boolText(p.Runtime))
	return it
}

// cgroupItem cgroup 驱动比对。
//
// 配置文件里没写这项时不算「不一致」：Docker 自身会挑一个默认值，
// 空配置并不代表意图与运行时冲突（口径同 readDockerIPv6 对「没写」的处理）。
func cgroupItem(cfg *DaemonConfig, facts daemonRuntimeFacts) ItemStatus {
	it := ItemStatus{Key: `cgroup-driver`, Label: labelCgroupDriver, Runtime: facts.cgroupDriver}
	if cfg.CgroupDriver == `` {
		it.Configured = `（未配置）`
		it.Status = StatusActive
		it.Note = `daemon.json 未指定，当前使用 Docker 默认：` + facts.cgroupDriver
		return it
	}
	it.Configured = cfg.CgroupDriver
	if cfg.CgroupDriver == facts.cgroupDriver {
		it.Status = StatusActive
		it.Note = `配置文件与运行时一致`
		return it
	}
	it.Status = StatusPendingRestart
	it.Note = fmt.Sprintf(`配置文件写的是 %s，实际生效值 %s，重启 Docker 后生效`,
		cfg.CgroupDriver, facts.cgroupDriver)
	return it
}
