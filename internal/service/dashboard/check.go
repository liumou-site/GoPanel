// check.go 首页体检卡片：把体检分值体系的横向总览折算成一行摘要。
//
// 为什么不复用 /system/check/nodes 让前端自己算：首页卡片只需要 6 个标量，
// 让浏览器去并发拉全部节点报告既慢又要重复处理超时；更关键的是
// **首页与体检页必须同源**——两处各算一遍均分，迟早出现「首页 92、体检页 88」。
//
// 代价说明：本函数会真的去采集各节点体检（本机读 30 秒缓存，受管节点走 agent）。
// 因此卡片数据不塞进 /dashboard/summary（那个接口被首页每次刷新都调），
// 而是单独一个 /dashboard/check 端点，由首页卡片独立短周期加载。
package dashboard

import (
	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"
)

// SetNodes 注入多主机节点能力（nil = 单机部署 / 未装配，总览只含本机）。
func (s *Service) SetNodes(nodes systemchecksvc.NodeLister) { s.nodes = nodes }

// CheckOverview 体检总览（首页卡片数据源）。
//
// 默认读上一次体检结果（快照，跨重启保留），不触发采集——首页每次打开都
// 重新 statfs 全部挂载点、逐节点发 agent 请求既慢又没必要。只有从来没有成功
// 结果时才真正采一轮并落盘。
//
// 不返回 error：汇总层刻意做成「单节点失败只影响该行」，此处若再造一个
// 几乎恒为 nil 的 error 返回值，调用方只会写出一个永不走到的分支。
func (s *Service) CheckOverview() *systemchecksvc.NodeSummary {
	return systemchecksvc.CachedOverview(s.nodes)
}

// RefreshCheckOverview 强制重新体检并落盘（首页卡片「重新体检」）。
func (s *Service) RefreshCheckOverview() *systemchecksvc.NodeSummary {
	return systemchecksvc.RefreshOverview(s.nodes)
}
