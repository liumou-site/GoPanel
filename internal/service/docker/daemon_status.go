// daemon_status.go Docker 守护进程配置的「实际生效状态」查询。
//
// daemon.json 是**意图**，引擎 /info 是**事实**：两者会不一致 ——
// 改完 daemon.json 没重启（写进去了但没生效）、或者配置被
// systemctl 命令行参数覆盖（文件里没写但其实开着）。只给一个开关，
// 用户分不清「我改了没生效」还是「本来就没开」。
//
// 本文件把配置项与引擎上报的运行时状态对齐，逐项给出「已生效 / 待重启」，
// 口径与防火墙域的 runStatus（已生效 / 已配置未生效）保持一致。
package docker

import (
	"context"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// 配置项生效状态取值。
const (
	// StatusActive 配置值已与运行时一致（生效）
	StatusActive = `active`
	// StatusPendingRestart 配置已写入 daemon.json，但运行时尚未生效（待重启）
	StatusPendingRestart = `pending_restart`
	// StatusUnknown 运行时状态读不到（引擎不可达），不臆断
	StatusUnknown = `unknown`
)

// ItemStatus 单个配置项的生效状态。
type ItemStatus struct {
	Key    string `json:"key"`    // 配置项标识（与 daemon.json 字段同名）
	Status string `json:"status"` // active / pending_restart / unknown
	// Configured 配置文件里的值（读不到为空）
	Configured string `json:"configured,omitempty"`
	// Runtime 引擎实际生效的值（读不到为空）
	Runtime string `json:"runtime,omitempty"`
	// Note 一句话说明（界面悬浮提示）
	Note string `json:"note,omitempty"`
}

// DaemonStatus Docker 守护进程配置的实际生效状态汇总。
type DaemonStatus struct {
	// Available 运行时状态是否可读（引擎可达才为 true）
	Available bool `json:"available"`
	// LiveRestore 是否开启（引擎 /info 上报的 LiveRestoreEnabled）
	LiveRestore bool `json:"live_restore"`
	// CgroupDriver 当前实际使用的 cgroup 驱动
	CgroupDriver string `json:"cgroup_driver"`
	// FirewallBackend 当前实际使用的防火墙后端（iptables / nftables / 空）
	FirewallBackend string `json:"firewall_backend,omitempty"`
	// IPv6 当前运行时是否启用了 IPv6（依据默认 bridge 网络判定）
	IPv6 bool `json:"ipv6"`
	// Experimental 是否开启试验特性（引擎 ExperimentalBuild）
	Experimental bool `json:"experimental"`
	// DataRoot 引擎实际使用的数据根目录
	DataRoot string `json:"data_root,omitempty"`
	// Items 各配置项逐项生效状态（key 为 daemon.json 字段名）
	Items []ItemStatus `json:"items"`
	// Note 汇总说明（读不到时的原因）
	Note string `json:"note,omitempty"`
}

// GetDaemonStatus 查询 Docker 守护进程配置的实际生效状态。
//
// 与 GetDaemonConfig（读文件）互补：本方法读引擎，两者比对得出「待重启」结论。
// 引擎不可达时返回 Available=false 的占位结果而不是错误 —— 配置页仍要能打开，
// 状态位显示「未知」比整页报错更贴近事实。
func (s *Service) GetDaemonStatus() *DaemonStatus {
	status := &DaemonStatus{Items: []ItemStatus{}}
	cfg, cfgErr := s.GetDaemonConfig()
	if cfgErr != nil {
		logger.Warn(`读取 daemon.json 失败，仅展示运行时状态`, zap.Error(cfgErr))
		cfg = nil
	}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		status.Note = `连接 Docker 引擎失败，无法获取实际生效状态`
		return status
	}
	defer func() { _ = cli.Close() }()
	info, err := cli.Info(ctx, client.InfoOptions{})
	if err != nil {
		logger.Warn(`查询 Docker 运行状态失败`, zap.Error(err))
		status.Note = `Docker 引擎未就绪，无法获取实际生效状态`
		return status
	}
	ei := info.Info
	status.Available = true
	status.LiveRestore = ei.LiveRestoreEnabled
	status.CgroupDriver = ei.CgroupDriver
	status.Experimental = ei.ExperimentalBuild
	status.DataRoot = ei.DockerRootDir
	if ei.FirewallBackend != nil {
		status.FirewallBackend = ei.FirewallBackend.Driver
	}
	status.IPv6 = s.defaultNetworkIPv6(ctx, cli)
	status.Items = buildDaemonStatusItems(cfg, status)
	return status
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

// buildDaemonStatusItems 逐项比对「配置意图」与「运行时事实」，产出状态列表。
//
// 配置读不到（cfg=nil）时全部记 unknown：不知道意图就无从判断是否生效。
func buildDaemonStatusItems(cfg *DaemonConfig, status *DaemonStatus) []ItemStatus {
	if cfg == nil {
		return []ItemStatus{
			{Key: `live-restore`, Status: StatusUnknown, Note: `无法读取 daemon.json，无法判断配置是否生效`},
		}
	}
	items := []ItemStatus{
		boolItem(`live-restore`, cfg.LiveRestore, status.LiveRestore,
			`Docker 守护进程崩溃 / 重启时保留运行中的容器`),
		boolItem(`ipv6`, cfg.IPv6, status.IPv6,
			`守护进程层启用 IPv6（新建网络才能启用 IPv6 地址族）`),
		boolItem(`experimental`, cfg.Experimental, status.Experimental,
			`开启试验特性（部分 IPv6 能力依赖它）`),
	}
	items = append(items, cgroupStatusItem(cfg, status))
	items = append(items, dataRootStatusItem(cfg, status))
	return items
}

// boolItem 布尔型配置项的状态比对。
func boolItem(key string, configured, runtime bool, note string) ItemStatus {
	it := ItemStatus{
		Key:        key,
		Configured: boolText(configured),
		Runtime:    boolText(runtime),
	}
	if configured == runtime {
		it.Status = StatusActive
		it.Note = note
	} else {
		it.Status = StatusPendingRestart
		it.Note = note + `；配置已写入 daemon.json，但尚未生效，重启 Docker 后生效`
	}
	return it
}

// cgroupStatusItem cgroup 驱动比对。
//
// 配置文件里没写这项时不算「不一致」：Docker 自身会挑一个默认值，
// 空配置并不代表意图与运行时冲突（口径同 readDockerIPv6 对「没写」的处理）。
func cgroupStatusItem(cfg *DaemonConfig, status *DaemonStatus) ItemStatus {
	it := ItemStatus{
		Key:        `cgroup-driver`,
		Configured: cfg.CgroupDriver,
		Runtime:    status.CgroupDriver,
		Note:       `cgroup 驱动（systemd / cgroupfs）`,
	}
	switch {
	case cfg.CgroupDriver == ``:
		it.Status = StatusActive
		it.Note = `daemon.json 未指定，使用 Docker 默认：` + status.CgroupDriver
	case cfg.CgroupDriver == status.CgroupDriver:
		it.Status = StatusActive
	default:
		it.Status = StatusPendingRestart
		it.Note += `；配置值是 ` + cfg.CgroupDriver + `，尚未生效，重启 Docker 后生效`
	}
	return it
}

// dataRootStatusItem 数据根目录比对。
func dataRootStatusItem(cfg *DaemonConfig, status *DaemonStatus) ItemStatus {
	it := ItemStatus{
		Key:        `data-root`,
		Configured: cfg.DataRoot,
		Runtime:    status.DataRoot,
		Note:       `Docker 数据存储根目录`,
	}
	switch {
	case cfg.DataRoot == ``:
		it.Status = StatusActive
		it.Note = `daemon.json 未指定，使用默认：` + status.DataRoot
	case cfg.DataRoot == status.DataRoot:
		it.Status = StatusActive
	default:
		it.Status = StatusPendingRestart
		it.Note += `；配置值是 ` + cfg.DataRoot + `，尚未生效，重启 Docker 后生效`
	}
	return it
}

// boolText 布尔值转展示文本（便于前端直接呈现「开 / 关」）。
func boolText(v bool) string {
	if v {
		return `开`
	}
	return `关`
}
