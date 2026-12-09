// store_proxy_url_nodes.go 节点来源的上游关联。
//
// 商店应用安装时按端口自动登记后端节点（upstream_node.app_ident = 应用标识），
// 节点是全局资源，可被任意上游引用——包括用户手工创建、app_ident 为空的
// 上游。站点绑定的正是这类上游时，仅按 upstream.app_ident 匹配会漏掉域名
// 地址，因此这里补一条「节点 → 绑定 → 上游」的路径。
package service

import (
	"strings"

	upstreamrepo "cnb.cool/liumou178/GoPanel/internal/repository/upstream"
)

// upstreamsByNodeAppIdent 按应用标识反查引用其自动创建节点的上游组，
// 返回 上游 uuid → 应用标识列表。查询失败返回空结果（不阻断已安装列表）。
func upstreamsByNodeAppIdent(idents []string) map[string][]string {
	out := map[string][]string{}
	nodes, err := upstreamrepo.NewNode().ListByAppIdents(idents)
	if err != nil || len(nodes) == 0 {
		return out
	}
	nodeApp := make(map[string]string, len(nodes))
	nodeUuids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		ident := strings.TrimSpace(node.AppIdent)
		if strings.Compare(node.Uuid, ``) == 0 || strings.Compare(ident, ``) == 0 {
			continue
		}
		nodeApp[node.Uuid] = ident
		nodeUuids = append(nodeUuids, node.Uuid)
	}
	if len(nodeUuids) == 0 {
		return out
	}
	binds, err := upstreamrepo.NewNodeBind().ListByNodeUuids(nodeUuids)
	if err != nil {
		return out
	}
	for _, bind := range binds {
		ident := nodeApp[bind.NodeUuid]
		if strings.Compare(bind.UpstreamUuid, ``) == 0 || strings.Compare(ident, ``) == 0 {
			continue
		}
		out[bind.UpstreamUuid] = append(out[bind.UpstreamUuid], ident)
	}
	return out
}
