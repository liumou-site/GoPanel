// daemon_status.go Docker 守护进程配置的「实际生效状态」查询。
//
// daemon.json 是**意图**，引擎 /info 是**事实**：两者会不一致 ——
// 改完 daemon.json 没重启（写进去了但没生效）、或者配置被
// systemctl 命令行参数覆盖（文件里没写但其实开着）。
//
// 因此本文件对每个配置项都给出**两个值**：配置文件里的值（Configured）
// 与引擎实际在用的值（Runtime）。只给「已生效 / 未生效」是看不出差别的 ——
// 用户要知道「我写的是 10m，实际跑的是 100m」这种具体差异。
//
// items 覆盖面板能编辑的**全部**配置项，不只是布尔开关：镜像加速、cgroup、
// 存储驱动、地址池、ulimit 这些同样会「改了没重启」，不能只有开关有状态。
package container

import (
	"context"
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	systypes "github.com/moby/moby/api/types/system"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// 配置项生效状态取值。
const (
	// StatusActive 配置值已与运行时一致（生效）
	StatusActive = `active`
	// StatusPendingRestart 配置值与运行时不一致（待重启）
	StatusPendingRestart = `pending_restart`
	// StatusUnknown 运行时状态读不到（引擎不可达），不臆断
	StatusUnknown = `unknown`
)

// ItemStatus 单个配置项的生效状态：把「配置值」与「实际生效值」并排给你。
type ItemStatus struct {
	Key string `json:"key"` // 配置项标识（与 daemon.json 字段同名）
	// Label 配置项中文名（界面直接呈现，避免前端再维护一份对照表）
	Label string `json:"label"`
	// Status active / pending_restart / runtime_only / unknown
	Status string `json:"status"`
	// Configured 配置文件里的值（未配置为空）
	Configured string `json:"configured,omitempty"`
	// Runtime 引擎实际生效的值（读不到为空）
	Runtime string `json:"runtime,omitempty"`
	// Note 一句话说明（界面悬浮提示）
	Note string `json:"note,omitempty"`
	// Applicable 当前引擎版本下该项是否可用（版本未知时一律为 true）
	Applicable bool `json:"applicable"`
	// Deprecated 当前引擎版本下该项是否已废弃（仍可用但不建议）
	Deprecated bool `json:"deprecated,omitempty"`
	// VersionNote 版本边界说明（该项有版本门槛时非空）
	VersionNote string `json:"version_note,omitempty"`
	// MinVersion 引入该项所需的最低版本文本（无门槛时为空）
	MinVersion string `json:"min_version,omitempty"`
	// Basic 是否为常用项（界面把它留在外层，高级项收进「高级配置」）
	//
	// 这个标记由后端下发而不是前端自己列一份：哪些项算「常用」是配置页的
	// 产品判断，散在 JSX 里就没人说得清「到底哪些项是常用项」。
	Basic bool `json:"basic"`
}

// DaemonStatus Docker 守护进程配置的实际生效状态汇总。
//
// 顶层的 LiveRestore / CgroupDriver 等字段是「运行时事实」的原始取值，
// 供界面在做不到逐项比对时兜底展示；判断是否生效统一看 Items。
type DaemonStatus struct {
	// Available 运行时状态是否可读（引擎可达才为 true）
	Available bool `json:"available"`
	// LiveRestore 是否开启（引擎 /info 上报的 LiveRestoreEnabled）
	LiveRestore bool `json:"live_restore"`
	// CgroupDriver 当前实际使用的 cgroup 驱动
	CgroupDriver string `json:"cgroup_driver,omitempty"`
	// FirewallBackend 当前实际使用的防火墙后端（iptables / nftables / 空）
	FirewallBackend string `json:"firewall_backend,omitempty"`
	// IPv6 当前运行时是否启用了 IPv6（依据默认 bridge 网络判定）
	IPv6 bool `json:"ipv6"`
	// Experimental 是否开启试验特性（引擎 ExperimentalBuild）
	Experimental bool `json:"experimental"`
	// DataRoot 引擎实际使用的数据根目录
	DataRoot string `json:"data_root,omitempty"`
	// StorageDriver 引擎实际使用的存储驱动
	StorageDriver string `json:"storage_driver,omitempty"`
	// BIP 默认 bridge 网络实际使用的网关地址（不作为时为空）
	BIP string `json:"bip,omitempty"`
	// DefaultAddressPools 实际生效的默认地址池（来自 dockerd 命令行参数，通常为空）
	DefaultAddressPools []string `json:"default_address_pools,omitempty"`
	// RegistryMirrors 实际生效的镜像加速地址（来自引擎 /info 的 RegistryConfig）
	RegistryMirrors []string `json:"registry_mirrors,omitempty"`
	// LogDriver 引擎实际使用的默认日志驱动
	LogDriver string `json:"log_driver,omitempty"`
	// LogOpts 引擎实际使用的默认日志配置
	LogOpts map[string]string `json:"log_opts,omitempty"`
	// EngineVersion 引擎版本原始串（读不到为空）
	EngineVersion string `json:"engine_version,omitempty"`
	// VersionSupported 引擎版本是否达到面板最低要求（版本未知时为 true，不误报）
	VersionSupported bool `json:"version_supported"`
	// VersionNote 版本相关说明（版本过低 / 未知时的解释）
	VersionNote string `json:"version_note,omitempty"`
	// Items 各配置项逐项生效状态（key 为 daemon.json 字段名）
	Items []ItemStatus `json:"items"`
	// StorageCapability 存储驱动能力：数据目录所在文件系统与由此收窄的可用驱动
	StorageCapability storageCapability `json:"storage_capability"`
	// Note 汇总说明（读不到时的原因）
	Note string `json:"note,omitempty"`
}

// daemonRuntimeFacts 从引擎读到的运行时事实，逐项与配置比对时只传这一份。
//
// 单独成结构体而不是直接塞进 DaemonStatus：状态汇总和比对输入是两件事，
// 后者少一个字段编译器就会提醒，前者不会。
type daemonRuntimeFacts struct {
	available      bool
	engineVersion  string
	registryMirror []string
	liveRestore    bool
	cgroupDriver   string
	iptables       bool
	ipv6           bool
	experimental   bool
	dataRoot       string
	storageDriver  string
	bip            string
	addressPools   []string
	logDriver      string
	logOpts        map[string]string
}

// GetDaemonStatus 查询 Docker 守护进程配置的实际生效状态。
//
// 与 GetDaemonConfig（读文件）互补：本方法读引擎，两者比对得出「待重启」结论。
// 引擎不可达时返回 Available=false 的占位结果而不是错误 —— 配置页仍要能打开，
// 状态位显示「未知」比整页报错更贴近事实。
func (s *Service) collectDaemonStatus() *DaemonStatus {
	status := &DaemonStatus{Items: []ItemStatus{}}
	cfg, cfgErr := s.GetDaemonConfig()
	if cfgErr != nil {
		logger.Warn(`读取 daemon.json 失败，仅展示运行时状态`, zap.Error(cfgErr))
		cfg = nil
	}
	facts, note := s.daemonRuntimeFacts()
	if !facts.available {
		status.Note = note
		status.Items = buildDaemonStatusItems(cfg, facts)
		annotateVersionSupport(status, facts.engineVersion)
		// 引擎不可达也要给能力结论：文件系统探测走 /proc/mounts，
		// 与 Docker 是否活着无关 —— 「引擎挂了、想改驱动救一把」正是需要的时刻。
		status.StorageCapability = s.probeStorageCapability(cfg, ``)
		return status
	}
	fillDaemonStatusFacts(status, facts)
	status.Available = true
	status.Items = buildDaemonStatusItems(cfg, facts)
	annotateVersionSupport(status, facts.engineVersion)
	status.StorageCapability = s.probeStorageCapability(cfg, facts.dataRoot)
	return status
}

// daemonRuntimeFacts 读取引擎 /info 与默认 bridge 网络，产出运行时事实。
//
// 引擎不可达时返回 available=false 与一句原因，不返回 error：调用方（配置页）
// 要的是「状态未知」而不是一个打不开的页面。
func (s *Service) daemonRuntimeFacts() (daemonRuntimeFacts, string) {
	facts := daemonRuntimeFacts{}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return facts, `连接 Docker 引擎失败，无法获取实际生效值`
	}
	defer func() { _ = cli.Close() }()
	info, err := cli.Info(ctx, client.InfoOptions{})
	if err != nil {
		logger.Warn(`查询 Docker 运行状态失败`, zap.Error(err))
		return facts, `Docker 引擎未就绪，无法获取实际生效值`
	}
	readEngineInfo(&facts, &info.Info)
	facts.engineVersion = s.engineVersionOf(ctx, cli)
	facts.ipv6 = s.defaultNetworkIPv6(ctx, cli)
	facts.bip = s.defaultNetworkGateway(ctx, cli)
	facts.available = true
	return facts, ``
}

// readEngineInfo 把引擎上报的信息搬进运行时事实。
//
// 拆出来是因为字段多、分支杂：留在这里可以一眼看完「我们到底读到了什么」，
// 而不用在获取连接、判空、网络查询之间来回找。
func readEngineInfo(facts *daemonRuntimeFacts, ei *systypes.Info) {
	facts.registryMirror = registryMirrorsFromInfo(ei)
	facts.liveRestore = ei.LiveRestoreEnabled
	facts.cgroupDriver = ei.CgroupDriver
	facts.experimental = ei.ExperimentalBuild
	facts.dataRoot = ei.DockerRootDir
	facts.storageDriver = ei.Driver
	facts.logDriver = ei.LoggingDriver
	facts.iptables = firewallBackendEnabled(ei)
	facts.addressPools = addressPoolTexts(ei.DefaultAddressPools)
}

// firewallBackendEnabled 判断引擎是否在用 iptables 系列后端下发规则。
//
// nftables 是 iptables 的替代实现，同样属于「开着」；后端上报为空时
// 不敢断言关闭（老引擎没这个字段），按开启处理 —— 宁可不报差异，
// 也不要因为读不到字段就吓用户一跳。
func firewallBackendEnabled(ei *systypes.Info) bool {
	if ei.FirewallBackend == nil || strings.Compare(ei.FirewallBackend.Driver, ``) == 0 {
		return true
	}
	driver := strings.ToLower(ei.FirewallBackend.Driver)
	return strings.Contains(driver, `iptables`) || strings.Contains(driver, `nftables`)
}

// fillDaemonStatusFacts 把运行时事实写入汇总结构（界面直接展示的部分）
func fillDaemonStatusFacts(status *DaemonStatus, facts daemonRuntimeFacts) {
	status.LiveRestore = facts.liveRestore
	status.CgroupDriver = facts.cgroupDriver
	status.IPv6 = facts.ipv6
	status.Experimental = facts.experimental
	status.DataRoot = facts.dataRoot
	status.StorageDriver = facts.storageDriver
	status.BIP = facts.bip
	status.DefaultAddressPools = facts.addressPools
	status.RegistryMirrors = facts.registryMirror
	status.LogDriver = facts.logDriver
	status.LogOpts = facts.logOpts
}

// defaultNetworkIPv6 判断运行时是否启用了 IPv6：看默认 bridge 网络的地址族。
//
// /info 本身不直接上报 daemon 的 ipv6 开关，但启用后默认 bridge 网络会带上
// IPv6 子网 —— 这是运行时事实，比读配置更能反映「现在到底能不能用 IPv6」。
func (s *Service) defaultNetworkIPv6(ctx context.Context, cli *client.Client) bool {
	res, err := cli.NetworkInspect(ctx, `bridge`, client.NetworkInspectOptions{})
	if err != nil {
		return false
	}
	return res.Network.EnableIPv6
}

// defaultNetworkGateway 读默认 bridge 网络实际使用的网关地址。
//
// 它是 bip 的运行时对照值：daemon.json 写了 172.17.0.1/16 而实际网关是
// 别的地址，说明那次改动还没生效。
func (s *Service) defaultNetworkGateway(ctx context.Context, cli *client.Client) string {
	res, err := cli.NetworkInspect(ctx, `bridge`, client.NetworkInspectOptions{})
	if err != nil {
		return ``
	}
	if res.Network.IPAM.Config == nil {
		return ``
	}
	for _, cfg := range res.Network.IPAM.Config {
		if cfg.Gateway.IsValid() && cfg.Gateway.Is4() {
			return cfg.Gateway.String()
		}
	}
	return ``
}

// registryMirrorsFromInfo 读引擎实际生效的镜像加速地址。
//
// /info 的 RegistryConfig 是「dockerd 真的加载了什么」，含 daemon.json 与
// 命令行参数两个来源；比对配置页写的那份，才知道重启后有没有真的换掉。
func registryMirrorsFromInfo(ei *systypes.Info) []string {
	if ei.RegistryConfig == nil {
		return nil
	}
	return append([]string{}, ei.RegistryConfig.Mirrors...)
}

// addressPoolTexts 把引擎上报的默认地址池转成 `base/size` 文本。
//
// 与 daemon.json 里的写法保持同形，配置值与实际值才能直接并排比对。
func addressPoolTexts(pools []systypes.NetworkAddressPool) []string {
	out := make([]string, 0, len(pools))
	for _, pool := range pools {
		base := pool.Base.String()
		if pool.Size <= 0 {
			out = append(out, base)
			continue
		}
		out = append(out, fmt.Sprintf(`%s,%d`, base, pool.Size))
	}
	return out
}
