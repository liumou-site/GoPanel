package aiassistant

import (
	"fmt"
	"sync"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	dashboardsvc "cnb.cool/liumou178/GoPanel/internal/service/dashboard"
)

// 面板概览缓存：一次对话触发的统计聚合较重（十余条 COUNT + Docker 探测），
// 30 秒内复用同一份结果，避免用户连续提问打爆数据库。
const panelCacheTTL = 30 * time.Second

var panelCache = struct {
	mu     sync.Mutex
	view   *aidata.PanelContextView
	expire time.Time
}{}

// PanelContext 返回面板只读概览（字段白名单，绝不含凭据/配置内容）。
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
	view := &aidata.PanelContextView{
		Summary: `GoPanel 面板资源概览（只读统计，不含任何凭据）`, Lines: lines,
	}
	panelCache.view, panelCache.expire = view, time.Now().Add(panelCacheTTL)
	return view, nil
}
