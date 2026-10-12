// store_uninstall_cleanup.go 卸载应用的关联网站 / 上游 / 后端节点级联清理。
//
// 关联链（按 app_ident 关联）：upstream.app_ident = 应用标识 →
// reverse_proxy.upstream_uuid（站点直挂上游）→ upstream_node.app_ident。
// 依赖方向决定清理顺序：网站 → 上游（事务内顺带清节点绑定）→ 后端节点；
// 后端节点是全局资源，仍被任何上游绑定时拒绝删除（自动保留并记日志），
// 上游仍绑有未删除的网站时同样保留，避免站点悬空。
package service

import (
	"fmt"
	"strings"

	proxydata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/proxy"
	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"
	upstreamdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/upstream"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	proxyrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/proxy"
	upstreamrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/upstream"
	proxysvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/proxy"
	upstreamsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/upstream"

	"go.uber.org/zap"
)

// storeUninstallRelated 应用卸载可级联清理的关联资源（网站 / 上游 / 后端节点）
type storeUninstallRelated struct {
	sites     []*proxydata.ReverseProxy
	upstreams []*upstreamdata.Upstream
	nodes     []*upstreamdata.Node
}

// gatherStoreUninstallRelated 按应用标识查关联资源：ident → 上游 → 站点；
// 节点按 app_ident 筛选。查询失败按空处理并记日志（级联清理是可选项，
// 不应阻断卸载主流程）。
func gatherStoreUninstallRelated(ident string) *storeUninstallRelated {
	rel := &storeUninstallRelated{}
	if strings.TrimSpace(ident) == `` {
		return rel
	}
	upstreams, _, err := upstreamrepo.NewUpstream().ListByAppIdents([]string{ident})
	if err != nil {
		logger.Warn(`查询应用关联上游失败`, zap.String(`ident`, ident), zap.Error(err))
	}
	rel.upstreams = upstreams
	if len(upstreams) > 0 {
		uuids := make([]string, 0, len(upstreams))
		for _, up := range upstreams {
			uuids = append(uuids, up.Uuid)
		}
		if sites, serr := proxyrepo.New().ListByUpstreamUuids(uuids); serr != nil {
			logger.Warn(`查询应用关联网站失败`, zap.String(`ident`, ident), zap.Error(serr))
		} else {
			rel.sites = sites
		}
	}
	appIdent := ident
	if nodes, _, nerr := upstreamrepo.NewNode().List(&upstreamdata.NodeQueryRequest{AppIdent: &appIdent}); nerr != nil {
		logger.Warn(`查询应用关联后端节点失败`, zap.String(`ident`, ident), zap.Error(nerr))
	} else {
		rel.nodes = nodes
	}
	return rel
}

// siteName 站点展示名（优先域名，退回名称）
func siteName(m *proxydata.ReverseProxy) string {
	if domain := strings.TrimSpace(m.DisplayDomain()); domain != `` {
		return domain
	}
	return m.Name
}

// siteNames 关联网站名清单
func (r *storeUninstallRelated) siteNames() []string {
	out := make([]string, 0, len(r.sites))
	for _, m := range r.sites {
		out = append(out, siteName(m))
	}
	return out
}

// upstreamNames 关联上游名清单
func (r *storeUninstallRelated) upstreamNames() []string {
	out := make([]string, 0, len(r.upstreams))
	for _, m := range r.upstreams {
		out = append(out, m.Name)
	}
	return out
}

// nodeNames 关联后端节点名清单
func (r *storeUninstallRelated) nodeNames() []string {
	out := make([]string, 0, len(r.nodes))
	for _, m := range r.nodes {
		out = append(out, fmt.Sprintf(`%s（%s）`, m.Name, m.Dial()))
	}
	return out
}

// previewStoreUninstall 组装卸载动作预览文案（含级联清理说明与关联资源清单）
func previewStoreUninstall(p *storedata.UninstallParams, rel *storeUninstallRelated) string {
	preview := `面板将执行：docker compose -f compose.yaml down（停止并删除容器`
	if p.DeleteVolumes {
		preview += `，并删除 compose 声明的数据卷）`
	} else {
		preview += `，数据卷保留）`
	}
	if p.DeleteImages {
		preview += "\n并删除 compose 声明的镜像（仍被其他容器使用的自动保留，重装需重新拉取）"
	}
	if p.RemoveDir {
		preview += "\n并删除应用安装目录（含编排文件与数据，不可恢复）"
	}
	if p.CleanupSites && len(rel.sites) > 0 {
		preview += fmt.Sprintf("\n并删除关联网站 %d 个：%s",
			len(rel.sites), strings.Join(rel.siteNames(), `、`))
	}
	if p.CleanupUpstreams && len(rel.upstreams) > 0 {
		preview += fmt.Sprintf("\n并删除关联上游 %d 个：%s",
			len(rel.upstreams), strings.Join(rel.upstreamNames(), `、`))
	}
	if p.CleanupNodes && len(rel.nodes) > 0 {
		preview += fmt.Sprintf("\n并删除关联后端节点 %d 个：%s（仍被其他上游占用的将保留）",
			len(rel.nodes), strings.Join(rel.nodeNames(), `、`))
	}
	return preview
}

// cleanupStoreRelated 按 网站 → 上游 → 后端节点 的依赖顺序级联删除关联资源。
// 单项失败不阻断整体（容器已清理，残留项记日志供手工处理）：
// 上游仍绑有未删除的网站时保留该上游；节点仍被任何上游占用时保留该节点。
// 返回追加到卸载日志的说明行。
func cleanupStoreRelated(ident string, p *storedata.UninstallParams, rel *storeUninstallRelated) []string {
	lines := make([]string, 0, 3)
	if p.CleanupSites && len(rel.sites) > 0 {
		lines = append(lines, deleteStoreRelatedSites(ident, rel))
	}
	if p.CleanupUpstreams && len(rel.upstreams) > 0 {
		lines = append(lines, deleteStoreRelatedUpstreams(ident, p, rel))
	}
	if p.CleanupNodes && len(rel.nodes) > 0 {
		lines = append(lines, deleteStoreRelatedNodes(ident, rel))
	}
	return lines
}

// deleteStoreRelatedSites 逐个删除关联网站（站点配置文件同步清理并重载）
func deleteStoreRelatedSites(ident string, rel *storeUninstallRelated) string {
	removed := 0
	for _, site := range rel.sites {
		if err := proxysvc.New().Delete(site.Uuid); err != nil {
			logger.Warn(`卸载应用删除关联网站失败`,
				zap.String(`ident`, ident), zap.String(`site_uuid`, site.Uuid), zap.Error(err))
			continue
		}
		removed++
	}
	return fmt.Sprintf(`关联网站已删除 %d/%d 个`, removed, len(rel.sites))
}

// deleteStoreRelatedUpstreams 删除关联上游；仍绑有未删除网站的自动保留
func deleteStoreRelatedUpstreams(ident string, p *storedata.UninstallParams, rel *storeUninstallRelated) string {
	boundSites := map[string]int{}
	if !p.CleanupSites {
		for _, site := range rel.sites {
			boundSites[site.UpstreamUuid]++
		}
	}
	removed, kept := 0, 0
	for _, up := range rel.upstreams {
		if boundSites[up.Uuid] > 0 {
			kept++
			logger.Warn(`卸载应用保留仍绑关联网站的上游`,
				zap.String(`ident`, ident), zap.String(`upstream_uuid`, up.Uuid))
			continue
		}
		if _, err := upstreamsvc.New().Delete(up.Uuid); err != nil {
			logger.Warn(`卸载应用删除关联上游失败`,
				zap.String(`ident`, ident), zap.String(`upstream_uuid`, up.Uuid), zap.Error(err))
			continue
		}
		removed++
	}
	line := fmt.Sprintf(`关联上游已删除 %d/%d 个`, removed, len(rel.upstreams))
	if kept > 0 {
		line += fmt.Sprintf(`（%d 个仍绑关联网站，已保留）`, kept)
	}
	return line
}

// deleteStoreRelatedNodes 删除关联后端节点；仍被其他上游占用的自动保留
func deleteStoreRelatedNodes(ident string, rel *storeUninstallRelated) string {
	removed, kept := 0, 0
	for _, node := range rel.nodes {
		if err := upstreamsvc.New().NodeDelete(node.Uuid); err != nil {
			kept++
			logger.Warn(`卸载应用删除后端节点失败（仍被上游占用或查询异常）`,
				zap.String(`ident`, ident), zap.String(`node_uuid`, node.Uuid), zap.Error(err))
			continue
		}
		removed++
	}
	line := fmt.Sprintf(`关联后端节点已删除 %d/%d 个`, removed, len(rel.nodes))
	if kept > 0 {
		line += fmt.Sprintf(`（%d 个仍被其他上游占用，已保留）`, kept)
	}
	return line
}
