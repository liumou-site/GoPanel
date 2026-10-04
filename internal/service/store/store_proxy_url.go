// store_proxy_url.go 已安装应用的代理访问地址组装。
//
// 应用端口自动创建的上游（upstream.app_ident = 应用标识）被反向代理绑定时，
// 已安装列表直接给出站点访问 URL（SSL 启用 → https），卡片可一键打开；
// 与端口直连访问方式（http://ip:port）并存。
package service

import (
	"strconv"
	"strings"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"

	proxyrepo "cnb.cool/liumou.site/GoPanel/internal/repository/proxy"
	upstreamrepo "cnb.cool/liumou.site/GoPanel/internal/repository/upstream"
)

// fillInstalledProxyURLs 批量填充已安装视图的代理访问地址（按应用标识关联：
// app_ident → 上游 → 绑定 → 反向代理站点；URL 去重，容量上限 5 防御异常数据）。
func fillInstalledProxyURLs(views []*storedata.InstalledView) {
	idents := make([]string, 0, len(views))
	byIdent := map[string][]*storedata.InstalledView{}
	for _, v := range views {
		if strings.TrimSpace(v.Ident) == `` {
			continue
		}
		idents = append(idents, v.Ident)
		byIdent[v.Ident] = append(byIdent[v.Ident], v)
	}
	if len(idents) == 0 {
		return
	}

	upRepo, bindRepo, proxyRepo := upstreamrepo.NewUpstream(), proxyrepo.NewBind(), proxyrepo.New()
	// 应用 → 上游
	upstreams, _, err := upRepo.ListByAppIdents(idents)
	if err != nil {
		return
	}
	if len(upstreams) == 0 {
		return
	}
	uuidsByApp := map[string]string{} // 上游 uuid → 应用标识
	upUuids := make([]string, 0, len(upstreams))
	for _, up := range upstreams {
		uuidsByApp[up.Uuid] = up.AppIdent
		upUuids = append(upUuids, up.Uuid)
	}
	// 上游 → 绑定
	binds, err := bindRepo.ListByUpstreamUuids(upUuids)
	if err != nil {
		return
	}
	proxyUuids := make([]string, 0, len(binds))
	seenProxy := map[string]bool{}
	for _, list := range binds {
		for _, b := range list {
			if !seenProxy[b.ProxyUuid] {
				seenProxy[b.ProxyUuid] = true
				proxyUuids = append(proxyUuids, b.ProxyUuid)
			}
		}
	}
	if len(proxyUuids) == 0 {
		return
	}
	// 绑定 → 站点
	sites, err := proxyRepo.ListByUuids(proxyUuids)
	if err != nil {
		return
	}
	// 应用标识 → 访问 URL（上游归并到应用，URL 去重）
	urlsByApp := map[string][]string{}
	seenURL := map[string]bool{}
	for upUuid, appIdent := range uuidsByApp {
		for _, b := range binds[upUuid] {
			site := sites[b.ProxyUuid]
			if site == nil || site.Type != proxydata.SiteTypeReverse {
				continue
			}
			url := proxyAccessURL(site)
			if url == `` || seenURL[appIdent+"|"+url] {
				continue
			}
			seenURL[appIdent+"|"+url] = true
			if len(urlsByApp[appIdent]) < 5 {
				urlsByApp[appIdent] = append(urlsByApp[appIdent], url)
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
	if domain == `` || strings.HasPrefix(domain, `:`) {
		return `` // 无域名（仅端口回退形态）不构成可点击的站点地址
	}
	if !strings.Contains(domain, `:`) {
		if port := site.ListenPort; port != 0 && port != 80 && port != 443 {
			domain += `:` + strconv.Itoa(port)
		}
	}
	scheme := `http`
	if site.SslEnabled == `on` {
		scheme = `https`
	}
	return scheme + `://` + domain
}
