// 反向代理详情视图：绑定的上游列表（含节点 dial 汇总）。
package proxy

import (
	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"
	"cnb.cool/liumou.site/GoPanel/internal/util"
)

// UpstreamViews 生成代理详情用的上游视图（含绑定信息与节点 dial 汇总）。
func (s *Service) UpstreamViews(binds []*proxydata.UpstreamBind) ([]*proxydata.UpstreamItem, error) {
	items := make([]*proxydata.UpstreamItem, 0, len(binds))
	if len(binds) == 0 {
		return items, nil
	}
	ids := make([]uint, 0, len(binds))
	for _, b := range binds {
		ids = append(ids, b.UpstreamId)
	}
	updated, _, err := s.up.List(&upstreamdata.QueryRequest{IDs: ids, Size: -1})
	if err != nil {
		return nil, err
	}
	upstreams := map[uint]*upstreamdata.Upstream{}
	for _, up := range updated {
		upstreams[up.Id] = up
	}
	details, err := s.upsvc.DialDetails(ids)
	if err != nil {
		return nil, err
	}
	for _, b := range binds {
		up, ok := upstreams[b.UpstreamId]
		if !ok {
			continue // 上游已被删除：跳过孤儿绑定
		}
		item := &proxydata.UpstreamItem{
			Id:       up.Id,
			Name:     up.Name,
			Protocol: up.Protocol,
			Online:   up.Online,
			Weight:   b.Weight,
			Backup:   b.Backup,
			BindId:   b.Id,
		}
		if detail := details[b.UpstreamId]; detail != nil {
			item.Dial = util.JoinDials(detail.Dials)
		}
		items = append(items, item)
	}
	return items, nil
}
