// collect.go 体检入口：把八类检查串起来，产出可直接展示的报告。
package systemcheck

import (
	"os"
	"time"

	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
)

// FirewallStatus 防火墙探测结果（只取体检关心的字段）。
//
// 由 FirewallStatusFunc 适配 firewall 域的 Status，避免本包直接依赖其内部结构。
type FirewallStatus struct {
	Backend   string // 当前实现：firewalld / ufw / nftables / iptables / none
	Available bool   // 是否有可用实现
	Enabled   bool   // 是否已开启
	Running   bool   // 服务是否在运行
	Supported bool   // 面板是否支持管理其规则
	Message   string // 附加说明
}

// FirewallStatusFunc 防火墙状态提供者（默认接 firewall 域，测试可替换）。
var FirewallStatusFunc = defaultFirewallStatus

// defaultFirewallStatus 复用防火墙管理域的探测口径。
func defaultFirewallStatus() *FirewallStatus {
	status, _, err := firewallsvc.FirewallSvc.Status()
	if err != nil || status == nil {
		return nil
	}
	return &FirewallStatus{
		Backend:   status.Backend,
		Available: status.Available,
		Enabled:   status.Enabled,
		Running:   status.Running,
		Supported: status.Supported,
		Message:   status.Message,
	}
}

// Collect 执行一次完整体检。
func Collect() *Report {
	return collect(defaultProbe(), FirewallStatusFunc())
}

// collect 可注入依赖的体检实现（单测入口）。
func collect(p *probe, fw *FirewallStatus) *Report {
	report := &Report{
		Items:       make([]*Item, 0, 12),
		CollectedAt: now().UnixMilli(),
	}
	report.Hostname, _ = os.Hostname()

	if !p.IsLinux() {
		report.Unsupported = true
		report.Items = append(report.Items, &Item{
			Category: CategoryFstab,
			Level:    LevelInfo,
			Title:    `当前系统不支持宿主机体检`,
			Detail:   `挂载表 / fstab / inode 采集依赖 Linux 的 /proc 与 statfs，当前平台已跳过`,
		})
		summarize(report)
		return report
	}

	mounts := p.Mounts()
	report.Items = append(report.Items, checkFirewall(fw)...)
	report.Items = append(report.Items, checkFstab(p)...)
	report.Items = append(report.Items, checkDisk(p, mounts)...)
	report.Items = append(report.Items, checkSpecial(p)...)
	report.Items = append(report.Items, checkJournal(p)...)
	report.Items = append(report.Items, checkDocker(p, mounts)...)
	report.Items = append(report.Items, checkCommon(p, mounts)...)
	report.Items = append(report.Items, ToolCallAdvice(report.Items)...)
	// 探不到的项不产出体检项（不扣分），但降级事实必须写进 Notes：
	// 「没查到」与「查了没问题」对用户是两回事。
	report.Notes = append(report.Notes, commonNotes(p)...)

	report.Items = dedupe(report.Items)
	sortItems(report.Items)
	summarize(report)
	return report
}

// CachedReport 带短时缓存的体检（页面刷新/多端同看时避免反复 statfs）。
//
// 缓存 30 秒：体检本身是只读轻操作，但挂载点多的机器 statfs 次数不少，
// 且用户点「重新体检」时会走 ForceCollect 绕开缓存。
func CachedReport() *Report {
	reportCache.mu.Lock()
	defer reportCache.mu.Unlock()
	if reportCache.report != nil && time.Since(reportCache.at) < reportCacheTTL {
		return reportCache.report
	}
	return refreshLocked()
}

// ForceCollect 跳过缓存重新体检（页面「重新体检」按钮）。
func ForceCollect() *Report {
	reportCache.mu.Lock()
	defer reportCache.mu.Unlock()
	return refreshLocked()
}

// refreshLocked 重新体检并写回缓存（调用方需持锁）。
func refreshLocked() *Report {
	report := Collect()
	reportCache.report = report
	reportCache.at = time.Now()
	return report
}
