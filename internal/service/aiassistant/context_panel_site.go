package aiassistant

import (
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	certificaterepo "cnb.cool/liumou178/GoPanel/internal/repository/certificate"
	proxyrepo "cnb.cool/liumou178/GoPanel/internal/repository/proxy"
	upstreamrepo "cnb.cool/liumou178/GoPanel/internal/repository/upstream"

	"go.uber.org/zap"
)

// panelSiteLimit 站点清单最多展示条数（其余仅给数量，避免概览过长）。
const panelSiteLimit = 30

// panelSiteLines 站点清单：域名、类型、转发目标、SSL 与启停状态。
// 助手分析「某域名 502 / 端口冲突 / 证书对不上」时，需要的是这份清单而不是站点数量。
func panelSiteLines() []string {
	sites, err := proxyrepo.New().ListAll()
	if err != nil {
		logger.Warn(`AI 概览读取站点清单失败`, zap.Error(err))
		return nil
	}
	if len(sites) == 0 {
		return []string{`站点清单：暂无反向代理站点`}
	}
	upstreamNames := upstreamNameMap()
	certNames := certNameMap()
	lines := []string{fmt.Sprintf(`站点清单（共 %d 个，按创建顺序，最多展示 %d 个）：`, len(sites), panelSiteLimit)}
	for index, site := range sites {
		if index >= panelSiteLimit {
			break
		}
		lines = append(lines, siteSummaryLine(site, upstreamNames, certNames))
	}
	if len(sites) > panelSiteLimit {
		lines = append(lines, fmt.Sprintf(`（其余 %d 个站点未展示）`, len(sites)-panelSiteLimit))
	}
	return lines
}

// siteSummaryLine 单个站点的一行摘要。
func siteSummaryLine(site *proxydata.ReverseProxy, upstreamNames, certNames map[string]string) string {
	parts := []string{
		fmt.Sprintf(`- %s`, site.DisplayDomain()),
		`类型 ` + siteTypeName(site.Type),
	}
	if target := siteTargetText(site, upstreamNames); strings.Compare(target, ``) != 0 {
		parts = append(parts, target)
	}
	switch {
	case strings.Compare(site.SslEnabled, `on`) != 0:
		parts = append(parts, `SSL 关`)
	case strings.Compare(certNames[site.SslCertUuid], ``) != 0:
		parts = append(parts, `SSL 证书「`+certNames[site.SslCertUuid]+`」`)
	default:
		parts = append(parts, `SSL 开（未绑定托管证书）`)
	}
	parts = append(parts, siteStatusName(site.Status))
	return strings.Join(parts, `，`)
}

// siteTargetText 站点转发目标：上游组 / 静态目录 / 四层转发地址。
func siteTargetText(site *proxydata.ReverseProxy, upstreamNames map[string]string) string {
	switch site.Type {
	case proxydata.SiteTypeStatic:
		if strings.Compare(site.SiteDir, ``) != 0 {
			return `目录 ` + site.SiteDir
		}
		return ``
	case proxydata.SiteTypeTCP:
		if strings.Compare(site.ProxyTarget, ``) != 0 {
			protocol := site.ProxyProtocol
			if strings.Compare(protocol, ``) == 0 {
				protocol = `tcp`
			}
			return fmt.Sprintf(`转发 %s %s`, protocol, site.ProxyTarget)
		}
		return ``
	}
	if name := upstreamNames[site.UpstreamUuid]; strings.Compare(name, ``) != 0 {
		return `上游「` + name + `」`
	}
	if strings.Compare(site.UpstreamUuid, ``) != 0 {
		return `上游组已不存在`
	}
	return `未绑定上游组`
}

// siteTypeName 站点类型展示名。
func siteTypeName(siteType string) string {
	switch siteType {
	case proxydata.SiteTypeReverse:
		return `反向代理`
	case proxydata.SiteTypeStatic:
		return `静态站点`
	case proxydata.SiteTypeSub:
		return `子站点`
	case proxydata.SiteTypeTCP:
		return `四层代理`
	default:
		if strings.Compare(siteType, ``) == 0 {
			return `未标注`
		}
		return siteType
	}
}

// siteStatusName 站点启停状态展示名。
func siteStatusName(status string) string {
	if strings.Compare(status, `enabled`) == 0 || strings.Compare(status, ``) == 0 {
		return `启用`
	}
	return `已停用`
}

// upstreamNameMap 上游组 uuid → 名称（站点清单解析绑定关系用）。
func upstreamNameMap() map[string]string {
	rows, _, err := upstreamrepo.NewUpstream().List(nil)
	if err != nil {
		logger.Warn(`AI 概览读取上游组名称失败`, zap.Error(err))
		return nil
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Uuid] = row.Name
	}
	return out
}

// certNameMap 证书 uuid → 名称（只查 uuid/name，不加载证书 PEM）。
func certNameMap() map[string]string {
	out, err := certificaterepo.New().NameMap()
	if err != nil {
		logger.Warn(`AI 概览读取证书名称失败`, zap.Error(err))
		return nil
	}
	return out
}
