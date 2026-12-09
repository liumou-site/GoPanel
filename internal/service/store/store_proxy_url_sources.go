// store_proxy_url_sources.go 已安装应用与上游资产的关联解析。
//
// 两条来源路径合并（任一命中即视为该应用的上游）：
//   - 上游自身记录了来源应用（upstream.app_ident，商店安装自动创建的上游）；
//   - 上游引用了应用自动创建的后端节点（upstream_node.app_ident）。
//     用户手工创建上游（app_ident 为空）时这是唯一的关联线索。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	upstreamrepo "cnb.cool/liumou178/GoPanel/internal/repository/upstream"
)

// installedViewIndex 提取有效应用标识并建立 标识 → 视图 索引（同标识可能有
// 多条安装记录：不同版本/重装残留）。
func installedViewIndex(views []*storedata.InstalledView) (
	[]string, map[string][]*storedata.InstalledView,
) {
	idents := make([]string, 0, len(views))
	byIdent := make(map[string][]*storedata.InstalledView, len(views))
	for _, v := range views {
		ident := strings.TrimSpace(v.Ident)
		if strings.Compare(ident, ``) == 0 {
			continue
		}
		idents = append(idents, ident)
		byIdent[ident] = append(byIdent[ident], v)
	}
	return idents, byIdent
}

// upstreamProxySourcesAt 解析 上游 uuid → 来源应用标识集合，并返回去重后的
// 上游 uuid 列表。一个上游可能同时归属多个应用（上游 app_ident 与组内节点
// app_ident 不同，或组内混挂了多个应用的节点），因此值是标识列表。
func upstreamProxySourcesAt(idents []string) (map[string][]string, []string) {
	sources := map[string][]string{}
	// 路径一：上游自身的来源应用标识
	if upstreams, _, err := upstreamrepo.NewUpstream().ListByAppIdents(idents); err == nil {
		for _, up := range upstreams {
			addProxySource(sources, up.Uuid, up.AppIdent)
		}
	}
	// 路径二：上游引用了应用自动创建的后端节点
	for upUUID, upIdents := range upstreamsByNodeAppIdent(idents) {
		for _, ident := range upIdents {
			addProxySource(sources, upUUID, ident)
		}
	}
	uuids := make([]string, 0, len(sources))
	for uuid := range sources {
		uuids = append(uuids, uuid)
	}
	return sources, uuids
}

// addProxySource 记录「上游 → 应用标识」（同键去重，空值跳过）。
func addProxySource(sources map[string][]string, upUUID, ident string) {
	ident = strings.TrimSpace(ident)
	if strings.Compare(upUUID, ``) == 0 || strings.Compare(ident, ``) == 0 {
		return
	}
	for _, existing := range sources[upUUID] {
		if strings.Compare(existing, ident) == 0 {
			return
		}
	}
	sources[upUUID] = append(sources[upUUID], ident)
}
