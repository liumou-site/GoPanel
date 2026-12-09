package servicemgr

// parse_caddy.go Caddyfile 站点提取器。
//
// 站点块的块名/参数即站点地址（域名、:端口、通配域名），
// 块内提取 root 与 reverse_proxy（含 handle / handle_path / route 子块）。
// 全局选项块（行首直接是 {）与命名片段 (name) 跳过。

import (
	"strconv"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// parseCaddySites 解析 Caddyfile 并返回全部站点。
func parseCaddySites(content, source string) []servicemgrdata.SiteInfo {
	blocks := parseBlocks(content, true)
	out := []servicemgrdata.SiteInfo{}
	for _, b := range blocks {
		addrs := append([]string{b.name}, b.args...)
		if site := caddyBlockSite(addrs, b, source); site != nil {
			out = append(out, *site)
		}
	}
	return out
}

// caddyBlockSite 将一个站点块提取为站点；全局块/命名片段返回 nil。
func caddyBlockSite(addrs []string, b *ngBlock,
	source string) *servicemgrdata.SiteInfo {
	if len(addrs) == 0 || strings.Compare(strings.TrimSpace(addrs[0]), ``) == 0 || strings.HasPrefix(addrs[0], `(`) {
		// 空块名为全局选项块（行首直接是 {），命名片段 (name) 为可复用片段，均非站点
		return nil
	}
	site := &servicemgrdata.SiteInfo{
		Source: source, Domains: []string{}, Listen: []string{},
		Roots: []string{}, Upstreams: []string{},
	}
	for _, addr := range addrs {
		collectCaddyAddress(strings.Trim(addr, `,`), site)
	}
	collectCaddyDirectives(b, site)
	if len(site.Domains) == 0 {
		site.Domains = []string{`(默认站点)`}
	}
	return site
}

// collectCaddyAddress 解析站点地址：:端口 / 域名 / 域名:端口。
func collectCaddyAddress(addr string, site *servicemgrdata.SiteInfo) {
	addr = strings.TrimSpace(addr)
	if strings.Compare(addr, ``) == 0 {
		return
	}
	if i := strings.Index(addr, `://`); i >= 0 {
		addr = addr[i+3:]
	}
	if strings.HasPrefix(addr, `:`) {
		site.Listen = appendUnique(site.Listen, addr[1:])
		return
	}
	if i := strings.LastIndex(addr, `:`); i >= 0 {
		if _, err := strconv.Atoi(addr[i+1:]); err == nil {
			site.Domains = appendUnique(site.Domains, addr[:i])
			site.Listen = appendUnique(site.Listen, addr[i+1:])
			return
		}
	}
	site.Domains = appendUnique(site.Domains, addr)
}

// collectCaddyDirectives 提取块内（含一层子块）的 root 与 reverse_proxy。
func collectCaddyDirectives(b *ngBlock, site *servicemgrdata.SiteInfo) {
	visit := func(lines []string) {
		for _, line := range lines {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			switch f[0] {
			case `root`:
				site.Roots = appendUnique(site.Roots, f[len(f)-1])
			case `reverse_proxy`:
				for _, tok := range f[1:] {
					if !strings.HasPrefix(tok, `/`) && !strings.HasPrefix(tok, `@`) {
						site.Upstreams = appendUnique(site.Upstreams, tok)
					}
				}
			}
		}
	}
	visit(b.lines)
	for _, sub := range b.blocks {
		visit(sub.lines)
	}
}
