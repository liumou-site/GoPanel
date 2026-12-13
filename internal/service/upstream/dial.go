// 上游 → 后端 dial 列表的唯一出口。
//
// 上游经绑定关系引用节点资源，列表/详情/代理渲染统一走此处汇总，
// 避免历史多处各自实现的发散。DialDetails 导出供 proxy 域复用。
package upstream

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// DialDetail 单个上游的 dial 汇总。
type DialDetail struct {
	Nodes       []*upstreamdata.Node // 绑定的节点资源（按绑定顺序）
	Dials       []string             // dial 地址列表
	Online      string               // 在线状态汇总（on=有节点在线，off=全部离线）
	LoadBalance enum.LoadBalance     // 所属上游组的负载均衡策略
}

// DialDetails 批量计算多个上游的 dial 汇总（绑定 + 节点 + 组策略）。
func (s *Service) DialDetails(upstreamUuids []string) (map[string]*DialDetail, error) {
	result := map[string]*DialDetail{}
	if len(upstreamUuids) == 0 {
		return result, nil
	}
	bindMap, err := s.bind.ListByUpstreamUuids(upstreamUuids)
	if err != nil {
		return nil, err
	}
	lbMap, err := s.loadBalances(upstreamUuids)
	if err != nil {
		return nil, err
	}
	return s.assembleDials(upstreamUuids, bindMap, lbMap)
}

// loadBalances 批量读取上游组的负载均衡策略（列表/渲染都按组策略）。
func (s *Service) loadBalances(uuids []string) (map[string]enum.LoadBalance, error) {
	rows, _, err := s.up.List(&upstreamdata.QueryRequest{Uuids: uuids, Size: -1})
	if err != nil {
		return nil, err
	}
	out := make(map[string]enum.LoadBalance, len(rows))
	for _, row := range rows {
		out[row.Uuid] = row.LoadBalance.Normalize()
	}
	return out, nil
}

// DialJoined 批量返回上游 dial 拼接字符串（key 为上游 UUID）。
func (s *Service) DialJoined(upstreamUuids []string) (map[string]string, error) {
	details, err := s.DialDetails(upstreamUuids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(details))
	for id, d := range details {
		out[id] = util.JoinDials(d.Dials)
	}
	return out, nil
}

// NodeViewsBatch 批量装配多个上游的节点视图（两次查询：绑定 + 节点）。
// 供导出等「一次要全部上游明细」的场景使用，避免逐上游 N+1。
func (s *Service) NodeViewsBatch(upstreamUuids []string) (map[string][]upstreamdata.NodeView, error) {
	result := make(map[string][]upstreamdata.NodeView, len(upstreamUuids))
	if len(upstreamUuids) == 0 {
		return result, nil
	}
	bindMap, err := s.bind.ListByUpstreamUuids(upstreamUuids)
	if err != nil {
		return nil, err
	}
	nodeUuids := make([]string, 0, len(upstreamUuids)*2)
	for _, binds := range bindMap {
		for _, b := range binds {
			nodeUuids = append(nodeUuids, b.NodeUuid)
		}
	}
	nodeMap, err := s.node.ListByUuids(nodeUuids)
	if err != nil {
		return nil, err
	}
	for _, uuid := range upstreamUuids {
		binds := bindMap[uuid]
		views := make([]upstreamdata.NodeView, 0, len(binds))
		for _, b := range binds {
			node, ok := nodeMap[b.NodeUuid]
			if !ok {
				continue // 节点已被删除：孤儿绑定跳过
			}
			views = append(views, upstreamdata.NodeView{Node: *node, Weight: b.Weight, Backup: b.Backup})
		}
		result[uuid] = views
	}
	return result, nil
}

// nodeViews 上游绑定的节点视图（节点字段 + 绑定权重/备用）。
func (s *Service) nodeViews(upstreamUuid string) ([]upstreamdata.NodeView, error) {
	bindMap, err := s.bind.ListByUpstreamUuids([]string{upstreamUuid})
	if err != nil {
		return nil, err
	}
	detail, err := s.assembleView(bindMap[upstreamUuid])
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// assembleDials 由绑定关系批量装配各上游的 dial 汇总。
func (s *Service) assembleDials(upstreamUuids []string, bindMap map[string][]*upstreamdata.NodeBind, lbMap map[string]enum.LoadBalance) (map[string]*DialDetail, error) {
	nodeUuids := make([]string, 0, len(bindMap)*2)
	for _, binds := range bindMap {
		for _, b := range binds {
			nodeUuids = append(nodeUuids, b.NodeUuid)
		}
	}
	nodeMap, err := s.node.ListByUuids(nodeUuids)
	if err != nil {
		return nil, err
	}
	result := make(map[string]*DialDetail, len(upstreamUuids))
	for _, uuid := range upstreamUuids {
		detail := &DialDetail{Online: `off`, LoadBalance: lbMap[uuid]}
		if len(detail.LoadBalance) == 0 {
			detail.LoadBalance = enum.LoadBalanceRoundRobin
		}
		for _, b := range bindMap[uuid] {
			node, ok := nodeMap[b.NodeUuid]
			if !ok {
				continue // 节点已被删除：孤儿绑定跳过
			}
			if !node.Status.IsEnabled() {
				continue // 禁用节点不参与转发与在线汇总
			}
			detail.Nodes = append(detail.Nodes, node)
			if dial := node.Dial(); strings.Compare(dial, ``) != 0 {
				detail.Dials = append(detail.Dials, dial)
			}
			if node.Online == enum.OnlineOn {
				detail.Online = `on`
			}
		}
		result[uuid] = detail
	}
	return result, nil
}

// assembleView 单个上游的绑定 → 节点视图装配。
func (s *Service) assembleView(binds []*upstreamdata.NodeBind) ([]upstreamdata.NodeView, error) {
	if len(binds) == 0 {
		return []upstreamdata.NodeView{}, nil
	}
	nodeUuids := make([]string, 0, len(binds))
	for _, b := range binds {
		nodeUuids = append(nodeUuids, b.NodeUuid)
	}
	nodeMap, err := s.node.ListByUuids(nodeUuids)
	if err != nil {
		return nil, err
	}
	views := make([]upstreamdata.NodeView, 0, len(binds))
	for _, b := range binds {
		node, ok := nodeMap[b.NodeUuid]
		if !ok {
			continue // 节点已被删除：孤儿绑定跳过
		}
		views = append(views, upstreamdata.NodeView{Node: *node, Weight: b.Weight, Backup: b.Backup})
	}
	return views, nil
}
