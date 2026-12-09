// 反向代理详情视图：绑定的单个上游项（含节点 dial 汇总）。
package proxy

import (
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// UpstreamView 生成代理详情用的上游视图（节点 dial 汇总）。
// 未绑定或上游已被删除时返回 nil（详情展示按未绑定处理）。
func (s *Service) UpstreamView(upstreamUuid string) (*proxydata.UpstreamItem, error) {
	if strings.Compare(upstreamUuid, ``) == 0 {
		return nil, nil
	}
	rows, _, err := s.up.List(&upstreamdata.QueryRequest{Uuids: []string{upstreamUuid}, Size: -1})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil // 上游已被删除：孤儿引用按未绑定展示
	}
	up := rows[0]
	item := &proxydata.UpstreamItem{
		Uuid:     up.Uuid,
		Name:     up.Name,
		Protocol: up.Protocol,
		Online:   up.Online,
	}
	details, err := s.upsvc.DialDetails([]string{up.Uuid})
	if err != nil {
		return nil, err
	}
	if detail := details[up.Uuid]; detail != nil {
		item.Dial = util.JoinDials(detail.Dials)
	}
	return item, nil
}
