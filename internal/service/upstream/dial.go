// 上游 → 后端 dial 列表的唯一出口。
//
// 上游经绑定关系引用节点资源，列表/详情/代理渲染统一走此处汇总，
// 避免历史多处各自实现的发散。DialDetails 导出供 proxy 域复用。
package upstream

import (
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"
	"cnb.cool/liumou.site/GoPanel/internal/util"
)

// DialDetail 单个上游的 dial 汇总。
type DialDetail struct {
	Nodes  []*upstreamdata.Node // 绑定的节点资源（按绑定顺序）
	Dials  []string             // dial 地址列表
	Online string               // 在线状态汇总（on=有节点在线，off=全部离线）
}

// DialDetails 批量计算多个上游的 dial 汇总（两次查询：绑定 + 节点）。
func (s *Service) DialDetails(upstreamIDs []uint) (map[uint]*DialDetail, error) {
	result := map[uint]*DialDetail{}
	if len(upstreamIDs) == 0 {
		return result, nil
	}
	bindMap, err := s.bind.ListByUpstreamIds(upstreamIDs)
	if err != nil {
		return nil, err
	}
	return s.assembleDials(upstreamIDs, bindMap)
}

// DialJoined 批量返回上游 dial 拼接字符串（key 为上游 ID）。
func (s *Service) DialJoined(upstreamIDs []uint) (map[uint]string, error) {
	details, err := s.DialDetails(upstreamIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uint]string, len(details))
	for id, d := range details {
		out[id] = util.JoinDials(d.Dials)
	}
	return out, nil
}

// nodeViews 上游绑定的节点视图（节点字段 + 绑定权重/备用）。
func (s *Service) nodeViews(upstreamID uint) ([]upstreamdata.NodeView, error) {
	bindMap, err := s.bind.ListByUpstreamIds([]uint{upstreamID})
	if err != nil {
		return nil, err
	}
	detail, err := s.assembleView(bindMap[upstreamID])
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// assembleDials 由绑定关系批量装配各上游的 dial 汇总。
func (s *Service) assembleDials(upstreamIDs []uint, bindMap map[uint][]*upstreamdata.NodeBind) (map[uint]*DialDetail, error) {
	nodeIds := make([]uint, 0, len(bindMap)*2)
	for _, binds := range bindMap {
		for _, b := range binds {
			nodeIds = append(nodeIds, b.NodeId)
		}
	}
	nodeMap, err := s.node.ListByIds(nodeIds)
	if err != nil {
		return nil, err
	}
	result := make(map[uint]*DialDetail, len(upstreamIDs))
	for _, id := range upstreamIDs {
		detail := &DialDetail{Online: `off`}
		for _, b := range bindMap[id] {
			node, ok := nodeMap[b.NodeId]
			if !ok {
				continue // 节点已被删除：孤儿绑定跳过
			}
			if node.Status != `enabled` {
				continue // 禁用节点不参与转发与在线汇总
			}
			detail.Nodes = append(detail.Nodes, node)
			if dial := node.Dial(); dial != `` {
				detail.Dials = append(detail.Dials, dial)
			}
			if node.Online == `on` {
				detail.Online = `on`
			}
		}
		result[id] = detail
	}
	return result, nil
}

// assembleView 单个上游的绑定 → 节点视图装配。
func (s *Service) assembleView(binds []*upstreamdata.NodeBind) ([]upstreamdata.NodeView, error) {
	if len(binds) == 0 {
		return []upstreamdata.NodeView{}, nil
	}
	nodeIds := make([]uint, 0, len(binds))
	for _, b := range binds {
		nodeIds = append(nodeIds, b.NodeId)
	}
	nodeMap, err := s.node.ListByIds(nodeIds)
	if err != nil {
		return nil, err
	}
	views := make([]upstreamdata.NodeView, 0, len(binds))
	for _, b := range binds {
		node, ok := nodeMap[b.NodeId]
		if !ok {
			continue // 节点已被删除：孤儿绑定跳过
		}
		views = append(views, upstreamdata.NodeView{Node: *node, Weight: b.Weight, Backup: b.Backup})
	}
	return views, nil
}
