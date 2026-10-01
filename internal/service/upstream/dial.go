// 上游 → 后端 dial 列表的唯一出口。
//
// 节点表是唯一事实来源，列表/详情/代理渲染统一走此处汇总，
// 避免历史多处各自实现的发散。DialDetails 导出供 proxy 域复用。
package upstream

import (
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"
	"cnb.cool/liumou.site/GoPanel/internal/util"
)

// DialDetail 单个上游的 dial 汇总。
type DialDetail struct {
	Nodes  []*upstreamdata.Node // 后端节点列表
	Dials  []string             // dial 地址列表
	Online string               // 在线状态汇总（on=有节点在线，off=全部离线）
}

// DialDetails 批量计算多个上游的 dial 汇总（一次查询）。
func (s *Service) DialDetails(upstreamIDs []uint) (map[uint]*DialDetail, error) {
	result := map[uint]*DialDetail{}
	if len(upstreamIDs) == 0 {
		return result, nil
	}
	nodeMap, err := s.node.ListByUpstreamIds(upstreamIDs)
	if err != nil {
		return nil, err
	}
	for _, id := range upstreamIDs {
		result[id] = buildDial(nodeMap[id])
	}
	return result, nil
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

// loadDial 查询单个上游的节点并汇总 dial。
func (s *Service) loadDial(upstreamID uint) (*DialDetail, error) {
	nodes, _, err := s.node.List(&upstreamdata.NodeQueryRequest{UpstreamID: &upstreamID, Size: -1})
	if err != nil {
		return nil, err
	}
	return buildDial(nodes), nil
}

// buildDial 由节点列表汇总 dial 与聚合在线状态。
func buildDial(nodes []*upstreamdata.Node) *DialDetail {
	detail := &DialDetail{Nodes: nodes, Online: `off`}
	for _, node := range nodes {
		if dial := node.Dial(); dial != `` {
			detail.Dials = append(detail.Dials, dial)
		}
		if node.Online == `on` {
			detail.Online = `on`
		}
	}
	return detail
}
