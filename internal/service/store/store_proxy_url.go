// store_proxy_url.go 已安装应用的代理访问地址组装。
//
// 应用端口自动创建的后端节点 / 上游被站点绑定时，已安装列表直接给出站点
// 访问 URL（SSL 启用 → https），卡片可一键打开；与端口直连访问方式
// （http://ip:port）并存。关联口径见 upstreamProxySourcesAt：
//   - 上游自身来源应用（upstream.app_ident）；
//   - 上游引用了应用自动创建的后端节点（upstream_node.app_ident）。
package service

import (
	"strconv"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	proxyrepo "cnb.cool/liumou178/GoPanel/internal/repository/proxy"
)

// proxyURLLimit 单个应用展示的域名地址上限（防御异常数据）
const proxyURLLimit = 5

// fillInstalledProxyURLs 批量填充已安装视图的代理访问地址
// （应用标识 → 上游 → 反向代理站点（单上游直挂）；URL 去重并按应用限流）。
func fillInstalledProxyURLs(views []*storedata.InstalledView) {
	idents, byIdent := installedViewIndex(views)
	if len(idents) == 0 {
		return
	}
	sources, upstreamUuids := upstreamProxySourcesAt(idents)
	if len(upstreamUuids) == 0 {
		return
	}
	sites, err := proxyrepo.New().ListByUpstreamUuids(upstreamUuids)
	if err != nil {
		return
	}
	urlsByApp := map[string][]string{}
	seenURL := map[string]bool{}
	for _, site := range sites {
		if strings.Compare(site.Type, proxydata.SiteTypeReverse) != 0 {
			continue
		}
		url := proxyAccessURL(site)
		if strings.Compare(url, ``) == 0 {
			continue
		}
		// 同一上游可能同时归属多个应用（上游来源与节点来源不同），逐个填充
		for _, ident := range sources[site.UpstreamUuid] {
			key := ident + `|` + url
			if seenURL[key] {
				continue
			}
			seenURL[key] = true
			if len(urlsByApp[ident]) < proxyURLLimit {
				urlsByApp[ident] = append(urlsByApp[ident], url)
			}
		}
	}
	for ident, urls := range urlsByApp {
		for _, v := range byIdent[ident] {
			v.ProxyURLs = urls
		}
	}
}

// proxyAccessURL 反向代理站点的对外访问地址（SSL 启用 → https）。
// 域名取首个；DisplayDomain 已为非默认监听端口拼接 :port（多域名截断
// 可能丢失，此处兜底补齐），默认端口 80/443 省略。
func proxyAccessURL(site *proxydata.ReverseProxy) string {
	domain := site.DisplayDomain()
	if idx := strings.IndexAny(domain, ",; "); idx >= 0 {
		domain = domain[:idx]
	}
	domain = strings.TrimSpace(domain)
	if strings.Compare(domain, ``) == 0 || strings.HasPrefix(domain, `:`) {
		return `` // 无域名（仅端口回退形态）不构成可点击的站点地址
	}
	if !strings.Contains(domain, `:`) {
		if port := site.ListenPort; port != 0 && port != 80 && port != 443 {
			domain += `:` + strconv.Itoa(port)
		}
	}
	scheme := `http`
	if strings.Compare(site.SslEnabled, `on`) == 0 {
		scheme = `https`
	}
	return scheme + `://` + domain
}
