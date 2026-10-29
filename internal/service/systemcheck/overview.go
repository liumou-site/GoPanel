// overview.go 体检总览的装配层：把「本机 + 受管节点」拼成一个可直接出图的摘要。
//
// 采集口径的唯一出口在节点上（节点侧 `/system/check` 与本机同一份代码），
// 本文件只负责：① 列出要体检的节点；② 并发拉取；③ 汇总成首页/体检页共用的
// NodeSummary。放在 service 层而不是各 handler 各写一遍，是为了让首页卡片与
// 体检页的多节点总览**只有一份实现**——两处各算一遍迟早数字对不上。
package systemcheck

// NodeLister 受管节点清单能力（由 hostnode 服务注入，本包不依赖其内部结构）。
type NodeLister interface {
	// OnlineNodes 全部在线节点（离线节点不发起调用：必然超时，白等一轮）。
	OnlineNodes() ([]*NodeView, error)
	// AgentGet 带节点令牌 GET 节点 agent 接口，把信封里的 data 解到 out。
	AgentGet(uuid, path string, out any) error
}

// NodeView 节点清单里的最小信息（名称 + UUID）。
type NodeView struct {
	Uuid string
	Name string
}

// LocalName 本机在总览里的展示名。
const LocalName = `本机`

// AggregateOverview 汇总「本机 + 全部在线受管节点」的体检总览。
//
// nodes 为 nil（未注入多主机节点能力 / 单机部署）时只体检本机，
// 与「没有受管节点」的语义一致，不制造空节点行。
func AggregateOverview(nodes NodeLister) *NodeSummary {
	targets := []NodeTarget{{Name: LocalName, Kind: NodeKindLocal}}
	if nodes != nil {
		if list, err := nodes.OnlineNodes(); err == nil {
			for _, node := range list {
				targets = append(targets, NodeTarget{Uuid: node.Uuid, Name: node.Name, Kind: NodeKindNode})
			}
		}
		// 读节点清单失败只回落成「只有本机」：首页不该因为节点表查询失败而空白，
		// 本机结论本身与多主机能力无关。
	}
	return AggregateNodes(targets, func(target NodeTarget) (*Report, error) {
		if target.Kind == NodeKindLocal {
			return CachedReport(), nil
		}
		report := &Report{}
		if err := nodes.AgentGet(target.Uuid, `/system/check`, report); err != nil {
			return nil, err
		}
		return report, nil
	})
}
