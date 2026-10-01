package servicemgr

// parse_nginx.go NGINX / OpenResty 配置的站点提取器。
//
// 从 server 块提取 server_name / listen / root，
// 从 location 块提取 root|alias / proxy_pass（upstream 组展开为节点列表）。

import (
	"strconv"
	"strings"

	servicemgrdata "cnb.cool/liumou.site/GoPanel/internal/model/servicemgr"
)

// parseNginxSites 解析 nginx 配置并返回全部站点。
func parseNginxSites(content, source string) []servicemgrdata.SiteInfo {
	blocks := parseBlocks(content, false)
	upstreams := collectUpstreams(blocks)
	out := []servicemgrdata.SiteInfo{}
	collectServers(blocks, func(srv *ngBlock) {
		if site := nginxServerSite(srv, upstreams, source); site != nil {
			out = append(out, *site)
		}
	})
	return out
}

// collectUpstreams 递归收集 upstream 组（组名 → server 地址列表）。
func collectUpstreams(blocks []*ngBlock) map[string][]string {
	out := map[string][]string{}
	var walk func([]*ngBlock)
	walk = func(items []*ngBlock) {
		for _, b := range items {
			if b.name == `upstream` && len(b.args) > 0 {
				servers := []string{}
				for _, line := range b.lines {
					f := strings.Fields(line)
					if len(f) > 1 && f[0] == `server` {
						servers = appendUnique(servers, f[1])
					}
				}
				out[b.args[0]] = servers
			}
			walk(b.blocks)
		}
	}
	walk(blocks)
	return out
}

// collectServers 递归收集 server 块。
func collectServers(blocks []*ngBlock, fn func(*ngBlock)) {
	for _, b := range blocks {
		if b.name == `server` {
			fn(b)
			continue
		}
		collectServers(b.blocks, fn)
	}
}

// nginxServerSite 将一个 server 块提取为站点。
func nginxServerSite(srv *ngBlock, upstreams map[string][]string,
	source string) *servicemgrdata.SiteInfo {
	site := &servicemgrdata.SiteInfo{
		Source: source, Domains: []string{}, Listen: []string{},
		Roots: []string{}, Upstreams: []string{},
	}
	for _, line := range srv.lines {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case `listen`:
			site.Listen = appendUnique(site.Listen, nginxListenPort(f[1]))
		case `server_name`:
			for _, d := range f[1:] {
				if d != `_` {
					site.Domains = appendUnique(site.Domains, d)
				}
			}
		case `root`:
			site.Roots = appendUnique(site.Roots, f[1])
		}
	}
	for _, loc := range srv.blocks {
		nginxLocation(loc, upstreams, site)
	}
	if len(site.Domains) == 0 {
		site.Domains = []string{`(默认站点)`}
	}
	return site
}

// nginxLocation 提取 location 块（含嵌套）中的站点根目录与代理后端。
func nginxLocation(loc *ngBlock, upstreams map[string][]string,
	site *servicemgrdata.SiteInfo) {
	for _, line := range loc.lines {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case `root`, `alias`:
			site.Roots = appendUnique(site.Roots, f[1])
		case `proxy_pass`:
			appendNginxTarget(f[1], upstreams, site)
		case `fastcgi_pass`:
			site.Upstreams = appendUnique(site.Upstreams, `fastcgi:`+f[1])
		}
	}
	for _, sub := range loc.blocks {
		nginxLocation(sub, upstreams, site)
	}
}

// appendNginxTarget 解析 proxy_pass 目标：去协议头，命中 upstream 组则展开节点。
func appendNginxTarget(target string, upstreams map[string][]string,
	site *servicemgrdata.SiteInfo) {
	target = strings.TrimSpace(target)
	if i := strings.Index(target, `://`); i >= 0 {
		target = target[i+3:]
	}
	target = strings.Split(target, `/`)[0]
	if nodes, ok := upstreams[target]; ok && len(nodes) > 0 {
		for _, node := range nodes {
			site.Upstreams = appendUnique(site.Upstreams, node)
		}
		return
	}
	site.Upstreams = appendUnique(site.Upstreams, target)
}

// nginxListenPort 从 listen 地址提取端口（0.0.0.0:8080 / [::]:8080 / 8080）。
func nginxListenPort(address string) string {
	if i := strings.LastIndex(address, `:`); i >= 0 {
		address = address[i+1:]
	}
	address = strings.Trim(address, `[]`)
	if _, err := strconv.Atoi(address); err != nil {
		return ``
	}
	return address
}
