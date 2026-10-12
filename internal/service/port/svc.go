package port

import (
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/firewall"

	"go.uber.org/zap"
)

// PortService 主机端口监听信息查询服务。
//
// 组合两部分数据：
//   - 监听端口（/proc/net 采集，含端口、协议、监听地址、进程号与进程路径）；
//   - 防火墙放行状态（复用防火墙模块的规则列表，按端口 + 协议匹配）。
//
// 从而在端口列表上直接标注「该端口是否已被防火墙放行」，
// 便于发现暴露在公网但未在防火墙中登记的端口。
type PortService struct {
	collector *Collector         // 端口采集器实例
	netSpeed  *netSpeedCollector // 进程网速采集器实例
}

// PortSvc 单例
var PortSvc = &PortService{collector: NewCollector(), netSpeed: newNetSpeedCollector()}

// firewallState 防火墙放行状态取值
const (
	fwAllowed  = `allowed`  // 已放行
	fwDenied   = `denied`   // 已显式拒绝
	fwUnknown  = `unknown`  // 防火墙开启但无对应规则（未放行）
	fwDisabled = `disabled` // 防火墙已安装但未启用
	fwNone     = `none`     // 未检测到防火墙
)

// PortListResult 端口列表查询结果
type PortListResult struct {
	List       []*ListeningPort         `json:"list"`        // 端口列表
	Total      int                      `json:"total"`       // 当前条件下数量
	Summary    *Summary                 `json:"summary"`     // 汇总（基于全部端口）
	Firewall   *firewalldata.PortStatus `json:"firewall"`    // 防火墙状态
	CollectOK  bool                     `json:"collect_ok"`  // 是否成功采集到端口
	CollectMsg string                   `json:"collect_msg"` // 采集失败时的提示信息
}

// List 查询监听端口列表（含防火墙放行状态）
func (s *PortService) List(q *Query) *PortListResult {
	all := s.collector.Collect()
	result := &PortListResult{
		CollectOK: true,
	}
	if len(all) == 0 {
		result.CollectOK = false
		result.CollectMsg = `未能采集到监听端口信息，可能缺少读取 /proc 的权限（请以 root 运行）`
	}
	result.Total = 0
	result.List = []*ListeningPort{}

	// 防火墙放行状态（探测失败时降级为 unknown，不影响端口展示）
	fwStatus, _, err := firewall.FirewallSvc.Status()
	fwRules := []*firewalldata.Rule{}
	if err != nil {
		logger.Warn(`查询防火墙状态失败，端口放行状态不可用`, zap.Error(err))
	} else {
		result.Firewall = fwStatus.ToPortStatus()
		if fwStatus != nil && fwStatus.Enabled && firewall.IsSupported(fwStatus.Backend) {
			rules, listErr := firewall.FirewallSvc.ListRules(fwStatus.Backend, &firewall.RuleQuery{})
			if listErr != nil {
				logger.Warn(`查询防火墙规则失败，端口放行状态不可用`,
					zap.String(`backend`, fwStatus.Backend), zap.Error(listErr))
			} else {
				fwRules = rules
			}
		}
	}
	annotateFirewall(all, fwStatus, fwRules)

	// 汇总必须放在放行状态标注之后，否则已放行 / 暴露未放行恒为 0
	result.Summary = Summarize(all)
	filtered := Filter(all, q)
	result.List = filtered
	result.Total = len(filtered)
	return result
}

// PortDetail 查询单个端口的详情（含匹配到的防火墙规则）
func (s *PortService) PortDetail(protocol string, portNum int) (*ListeningPort, []*firewalldata.Rule) {
	if portNum <= 0 || portNum > 65535 {
		return nil, nil
	}
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	list := s.collector.Collect()
	for _, item := range list {
		if item.Port != portNum {
			continue
		}
		if protocol != `` && strings.ToLower(item.Protocol) != protocol {
			continue
		}
		fwStatus, _, _ := firewall.FirewallSvc.Status()
		rules := []*firewalldata.Rule{}
		if fwStatus != nil && fwStatus.Enabled && firewall.IsSupported(fwStatus.Backend) {
			if got, err := firewall.FirewallSvc.ListRules(fwStatus.Backend, &firewall.RuleQuery{}); err == nil {
				rules = matchRules(got, item.Port, item.Protocol)
			}
		}
		annotateFirewall([]*ListeningPort{item}, fwStatus, rules)
		return item, rules
	}
	return nil, nil
}

// NetSpeed 查询进程实时网速（TCP 上传 / 下载，按进程聚合）。
// 基于 ss 的逐连接字节计数差值；两次调用间隔小于最小采样间隔时返回缓存结果。
func (s *PortService) NetSpeed() *NetSpeedResult {
	return s.netSpeed.collect()
}

// PortDetailResult 端口详情查询结果（端口信息 + 命中的防火墙规则）
type PortDetailResult struct {
	Port  *ListeningPort       `json:"port"`  // 端口信息
	Rules []*firewalldata.Rule `json:"rules"` // 命中的防火墙规则（未匹配时为空数组）
}

// Detail 查询单个端口的详情（含匹配到的防火墙规则）
func (s *PortService) Detail(protocol string, portNum int) *PortDetailResult {
	item, rules := s.PortDetail(protocol, portNum)
	if rules == nil {
		rules = []*firewalldata.Rule{}
	}
	return &PortDetailResult{Port: item, Rules: rules}
}
