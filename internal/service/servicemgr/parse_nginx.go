package servicemgr

// parse_nginx.go NGINX / OpenResty 配置的站点提取器。
//
// 从 server 块提取 server_name / listen / root，
// 从 location 块提取 root|alias / proxy_pass（upstream 组展开为节点列表）。

import (
	"strconv"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// nginxSnippet include 引入的配置片段（逻辑路径 + 内容）。
type nginxSnippet struct {
	path    string
	content string
}

// nginxIncludeReader 按来源文件与 include 模式读取被引入的配置片段。
// 模式串为配置里写的路径（容器内逻辑路径 / 宿主机路径，支持 glob）；
// 无片段命中返回空切片，读取器自身不可用时应为 nil。
type nginxIncludeReader func(sourceFile, pattern string) []nginxSnippet

// parseNginxSites 解析 nginx 配置并返回全部站点（不跟随 include）。
func parseNginxSites(content, source string) []servicemgrdata.SiteInfo { //nolint:unused // 仅供单元测试使用
	return parseNginxSitesWithIncludes(content, source, nil)
}

// parseNginxSitesWithIncludes 解析 nginx 配置并返回全部站点；
// read 非 nil 时跟随 server 块内的 include 片段（1Panel 等面板把反代
// location 拆在站点目录的 *.conf 片段里，主配置只留 include 行）。
func parseNginxSitesWithIncludes(content, source string, read nginxIncludeReader) []servicemgrdata.SiteInfo {
	blocks := parseBlocks(content, false)
	upstreams := collectUpstreams(blocks)
	out := []servicemgrdata.SiteInfo{}
	collectServers(blocks, func(srv *ngBlock) {
		if site := nginxServerSite(srv, upstreams, source, read); site != nil {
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
			if strings.Compare(b.name, `upstream`) == 0 && len(b.args) > 0 {
				servers := []string{}
				for _, line := range b.lines {
					f := strings.Fields(line)
					if len(f) > 1 && strings.Compare(f[0], `server`) == 0 {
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
		if strings.Compare(b.name, `server`) == 0 {
			fn(b)
			continue
		}
		collectServers(b.blocks, fn)
	}
}

// nginxServerSite 将一个 server 块提取为站点（read 非 nil 时合并 include 片段中的反代规则）。
func nginxServerSite(srv *ngBlock, upstreams map[string][]string,
	source string, read nginxIncludeReader) *servicemgrdata.SiteInfo {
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
				if strings.Compare(d, `_`) != 0 {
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
	for _, snippet := range nginxServerSnippets(srv, source, read) {
		// 片段里是 location 块（1Panel 格式）：复用 location 提取器合并后端与根目录
		for _, block := range parseBlocks(snippet.content, false) {
			if strings.Compare(block.name, `location`) == 0 {
				nginxLocation(block, upstreams, site)
			}
		}
	}
	if len(site.Domains) == 0 {
		site.Domains = []string{`(默认站点)`}
	}
	return site
}

// maxIncludeSnippets 单个 server 块最多读取的 include 片段文件数
const maxIncludeSnippets = 20

// nginxServerSnippets 读取 server 块 include 的片段文件（仅 *.conf glob 模式，
// 与 1Panel 的反代片段布局一致；read 为 nil 或无命中返回空）。
func nginxServerSnippets(srv *ngBlock, source string, read nginxIncludeReader) []nginxSnippet {
	if read == nil {
		return nil
	}
	out := []nginxSnippet{}
	for _, line := range srv.lines {
		f := strings.Fields(line)
		if len(f) < 2 || strings.Compare(f[0], `include`) != 0 {
			continue
		}
		pattern := strings.TrimSuffix(f[1], `;`)
		pattern = strings.Trim(pattern, "\"'")
		if !strings.HasSuffix(pattern, `*.conf`) {
			continue // 仅跟随站点片段 glob，避免把主配置公共引入当站点规则
		}
		for _, snippet := range read(source, pattern) {
			out = append(out, snippet)
			if len(out) >= maxIncludeSnippets {
				return out
			}
		}
	}
	return out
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
