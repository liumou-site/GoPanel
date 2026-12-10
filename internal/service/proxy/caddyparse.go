// caddyparse.go caddy 站点块的纯解析函数（官方 caddyfile 解析器封装，无副作用）。
package proxy

import (
	"fmt"
	"sort"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

// splitEmbeddedBlocks 按行号区间把内嵌站点块切出为片段文件，返回新主配置与片段内容。
func splitEmbeddedBlocks(content string,
	blocks []caddyfile.ServerBlock) (string, map[string]string, error) {
	lines := strings.Split(content, "\n")
	type span struct{ start, end int } // 0-based，闭区间
	spans := make([]span, 0, len(blocks))
	used := map[string]bool{}
	fragments := map[string]string{}
	for _, b := range blocks {
		start, end := blockLineSpan(&b, lines)
		if start < 0 || end >= len(lines) || end < start {
			return ``, nil, fmt.Errorf(`站点块行号越界（%d-%d），放弃拆分`, start+1, end+1)
		}
		// 片段名取首个站点地址；与既有片段重名时追加序号
		name := sanitizeCaddyName(b.Keys[0].Text)
		if strings.Compare(name, ``) == 0 {
			name = `site`
		}
		for i := 2; ; i++ {
			if !used[name+caddyFragmentExt] {
				break
			}
			name = fmt.Sprintf(`%s-%d`, sanitizeCaddyName(b.Keys[0].Text), i)
		}
		used[name+caddyFragmentExt] = true
		fragments[name+caddyFragmentExt] = strings.Join(lines[start:end+1], "\n") + "\n"
		spans = append(spans, span{start, end})
	}
	// 自后向前切除内嵌块，避免行号位移
	sort.Slice(spans, func(i, j int) bool { return spans[i].start > spans[j].start })
	for _, sp := range spans {
		lines = append(lines[:sp.start], lines[sp.end+1:]...)
	}
	return strings.Join(lines, "\n"), fragments, nil
}

// blockLineSpan 计算站点块在主配置中的行区间（含站点地址行与收尾大括号行）。
// 收尾 } 在 caddyfile 语法中独占一行且不构成 Token，按末指令行向后探测一行补入。
func blockLineSpan(b *caddyfile.ServerBlock, lines []string) (int, int) {
	start, end := -1, -1
	touch := func(line int) {
		if line < 1 {
			return
		}
		if start < 0 || line-1 < start {
			start = line - 1
		}
		if line-1 > end {
			end = line - 1
		}
	}
	for _, k := range b.Keys {
		touch(k.Line)
	}
	for _, seg := range b.Segments {
		for _, t := range seg {
			touch(t.Line + t.NumLineBreaks())
		}
	}
	if end >= 0 && end+1 < len(lines) && strings.Compare(strings.TrimSpace(lines[end+1]), `}`) == 0 {
		end++
	}
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	if end > len(lines)-1 {
		end = len(lines) - 1
	}
	return start, end
}

// blockSourceFile 站点块的来源文件（按站点地址 Token 的 File 判定）。
func blockSourceFile(b *caddyfile.ServerBlock) string {
	if len(b.Keys) == 0 {
		return ``
	}
	return b.Keys[0].File
}

// siteInfoFromBlock 从站点块提取统一站点信息；命名路由 / 片段定义返回 false。
func siteInfoFromBlock(b *caddyfile.ServerBlock, file string) (servicemgrdata.SiteInfo, bool) {
	if b.IsNamedRoute || len(b.Keys) == 0 {
		return servicemgrdata.SiteInfo{}, false
	}
	if strings.HasPrefix(strings.TrimSpace(b.Keys[0].Text), `(`) {
		return servicemgrdata.SiteInfo{}, false // 片段定义（snippet）
	}
	site := servicemgrdata.SiteInfo{Source: file}
	for _, k := range b.Keys {
		host, port := parseCaddyKey(k.Text)
		if strings.Compare(host, ``) != 0 {
			site.Domains = append(site.Domains, host)
		}
		if strings.Compare(port, ``) != 0 && len(site.Listen) == 0 {
			site.Listen = append(site.Listen, port)
		}
	}
	for _, seg := range b.Segments {
		if len(seg) == 0 {
			continue
		}
		args := make([]string, 0, len(seg))
		for _, t := range seg[1:] {
			args = append(args, t.Text)
		}
		switch seg[0].Text {
		case `root`:
			// root [matcher] <path>：取最后一个参数
			if len(args) >= 2 {
				site.Roots = append(site.Roots, args[len(args)-1])
			}
		case `reverse_proxy`:
			// reverse_proxy [matcher] <to>：跳过路径匹配器取首个后端
			for _, a := range args {
				if !strings.HasPrefix(a, `/`) {
					site.Upstreams = append(site.Upstreams, a)
					break
				}
			}
		}
	}
	return site, true
}

// mergeSiteInfo 合并同一片段文件内的多个站点块（域名 / 后端并集，端口与根目录取先到）。
func mergeSiteInfo(dst *servicemgrdata.SiteInfo, src *servicemgrdata.SiteInfo) {
	dst.Domains = append(dst.Domains, src.Domains...)
	if len(dst.Listen) == 0 {
		dst.Listen = src.Listen
	}
	dst.Roots = append(dst.Roots, src.Roots...)
	dst.Upstreams = append(dst.Upstreams, src.Upstreams...)
}

// parseCaddyKey 解析站点地址（[scheme://]host[:port][/path]）→ 主机与端口。
func parseCaddyKey(key string) (host, port string) {
	key = strings.TrimSpace(key)
	key = strings.TrimPrefix(key, `https://`)
	key = strings.TrimPrefix(key, `http://`)
	if i := strings.Index(key, `/`); i >= 0 {
		key = key[:i]
	}
	if strings.Compare(key, ``) == 0 {
		return ``, ``
	}
	if strings.HasPrefix(key, `:`) {
		return ``, strings.TrimPrefix(key, `:`)
	}
	if i := strings.LastIndex(key, `:`); i > 0 {
		return key[:i], key[i+1:]
	}
	return key, ``
}

// sanitizeCaddyName 站点地址转安全的片段文件名主体（保留点号便于辨识域名）。
// 端口型地址（`:80`）没有主机名，按 `default-<端口>` 命名：直接用端口号当
// 站点名会在列表里出现「80」这种无从辨认的记录。
func sanitizeCaddyName(key string) string {
	key = strings.TrimSpace(key)
	key = strings.TrimPrefix(key, `https://`)
	key = strings.TrimPrefix(key, `http://`)
	if i := strings.Index(key, `/`); i >= 0 {
		key = key[:i]
	}
	if port := strings.TrimPrefix(key, `:`); strings.Compare(port, key) != 0 {
		if strings.Compare(strings.TrimSpace(port), ``) == 0 {
			return `default`
		}
		return `default-` + port
	}
	var b strings.Builder
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), `-`)
}
