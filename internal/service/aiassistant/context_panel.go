package aiassistant

import (
	"fmt"
	"strings"
	"sync"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	dashboarddata "cnb.cool/liumou178/GoPanel/internal/model/dashboard"
	dashboardsvc "cnb.cool/liumou178/GoPanel/internal/service/dashboard"
	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
)

// 面板概览缓存：一次对话触发的统计聚合较重（十余条 COUNT + Docker 探测 + 明细查询），
// 30 秒内复用同一份结果，避免用户连续提问打爆数据库。
const panelCacheTTL = 30 * time.Second

var panelCache = struct {
	mu     sync.Mutex
	view   *aidata.PanelContextView
	expire time.Time
}{}

// PanelContext 返回面板只读概览（字段白名单，绝不含凭据/配置内容）。
//
// 内容分层：资源统计 → 主机指标 → 需关注的异常明细 → 站点清单。
// 助手据此判断「是谁过期 / 哪台离线 / 哪个容器没起来」，不必反问用户或凭空猜测。
func (s *Service) PanelContext() (*aidata.PanelContextView, error) {
	panelCache.mu.Lock()
	defer panelCache.mu.Unlock()
	if panelCache.view != nil && time.Now().Before(panelCache.expire) {
		return panelCache.view, nil
	}
	summary, err := dashboardsvc.New().Summary()
	if err != nil {
		return nil, fmt.Errorf(`读取面板概览失败：%w`, err)
	}
	if summary == nil {
		return nil, fmt.Errorf(`读取面板概览失败：统计数据为空`)
	}
	lines := panelSummaryLines(summary)
	lines = append(lines, panelSystemLines()...)
	lines = append(lines, panelDetailLines()...)
	lines = append(lines, panelSiteLines()...)
	view := &aidata.PanelContextView{
		Summary: fmt.Sprintf(`GoPanel 面板资源概览（本机数据，采集时间 %s；只读统计与配置摘要，不含凭据）`,
			time.Now().Format(`2006-01-02 15:04:05`)),
		Lines: lines,
	}
	panelCache.view, panelCache.expire = view, time.Now().Add(panelCacheTTL)
	return view, nil
}

// panelSummaryLines 面板资源统计、Docker 能力与主机体检总览。
func panelSummaryLines(summary *dashboarddata.Summary) []string {
	lines := []string{
		fmt.Sprintf(`反向代理站点：%d 个`, summary.Proxies),
		fmt.Sprintf(`SSL 证书：%d 张，其中已过期 %d 张`, summary.Certificates, summary.ExpiredCertificates),
		fmt.Sprintf(`上游组：%d 个，后端节点：%d 个（在线 %d / 离线 %d）`,
			summary.Upstreams, summary.BackendNodes, summary.BackendNodesOnline, summary.BackendNodesOffline),
		fmt.Sprintf(`受管主机节点：%d 台（在线 %d / 离线 %d），待审批接入申请 %d 个`,
			summary.HostNodes, summary.HostNodesOnline, summary.HostNodesOffline, summary.HostNodeApplies),
		fmt.Sprintf(`堡垒机主机：%d 台；DNS 账号：%d 个（正常 %d / 异常 %d）`,
			summary.SSHHosts, summary.DNSAccounts, summary.DNSAccountsOK, summary.DNSAccountsFail),
		fmt.Sprintf(`数据库实例：%d 个；已安装应用：%d 个`, summary.Databases, summary.InstalledApps),
	}
	if summary.DockerAvailable {
		lines = append(lines, fmt.Sprintf(`Docker 可用：容器 %d 个（运行 %d），镜像 %d 个`,
			summary.DockerContainers, summary.DockerRunning, summary.DockerImages))
	} else {
		lines = append(lines, `Docker 引擎不可用或未安装`)
	}
	if summary.Check.Available {
		lines = append(lines, fmt.Sprintf(`主机体检：平均 %d 分（%s），参与节点 %d 台，必须处理 %d 项 / 建议处理 %d 项`,
			summary.Check.Score, summary.Check.Grade, summary.Check.Nodes,
			summary.Check.Error, summary.Check.Warning))
	}
	return lines
}

// panelSystemLines 当前负载、CPU / 内存 / 磁盘水位与最满挂载点。
// 这些是「服务器变慢 / 磁盘告警」类问题的第一现场，缺失时助手只能猜。
func panelSystemLines() []string {
	metrics := sysinfosvc.SysInfoSvc.Metrics()
	if metrics == nil {
		return nil
	}
	lines := []string{fmt.Sprintf(`当前负载：1 分钟 %.2f / 5 分钟 %.2f / 15 分钟 %.2f`,
		metrics.Load1, metrics.Load5, metrics.Load15)}
	usage := make([]string, 0, 3)
	if metrics.CPU.Available {
		usage = append(usage, fmt.Sprintf(`CPU %.1f%%`, metrics.CPU.Percent))
	}
	if metrics.Memory.Available {
		usage = append(usage, fmt.Sprintf(`内存 %.1f%%（已用 %s / 共 %s）`,
			metrics.Memory.Percent, formatBytes(metrics.Memory.Used), formatBytes(metrics.Memory.Total)))
	}
	if metrics.DiskTotal.Available {
		usage = append(usage, fmt.Sprintf(`磁盘 %.1f%%（已用 %s / 共 %s）`,
			metrics.DiskTotal.Percent, formatBytes(metrics.DiskTotal.Used), formatBytes(metrics.DiskTotal.Total)))
	}
	if len(usage) > 0 {
		lines = append(lines, `资源水位：`+strings.Join(usage, `，`))
	}
	if disk, ok := busiestDisk(metrics.Disks); ok {
		lines = append(lines, fmt.Sprintf(`最满挂载点：%s 使用 %.1f%%（剩余 %s）`,
			disk.Mount, disk.Percent, formatBytes(disk.Free)))
	}
	return lines
}

// busiestDisk 返回使用率最高的可用挂载点（物理盘与 bind 挂载已由采集层择优）。
func busiestDisk(disks []sysinfosvc.Disk) (sysinfosvc.Disk, bool) {
	var top sysinfosvc.Disk
	found := false
	for _, disk := range disks {
		if !disk.Available || strings.Compare(disk.Mount, ``) == 0 {
			continue
		}
		if !found || disk.Percent > top.Percent {
			top, found = disk, true
		}
	}
	return top, found
}

// formatBytes 人类可读的容量（GB / MB 两档，运维语境下足够）。
func formatBytes(bytes uint64) string {
	const (
		mb = 1 << 20
		gb = 1 << 30
	)
	if bytes >= gb {
		return fmt.Sprintf(`%.1f GB`, float64(bytes)/gb)
	}
	return fmt.Sprintf(`%.0f MB`, float64(bytes)/mb)
}
