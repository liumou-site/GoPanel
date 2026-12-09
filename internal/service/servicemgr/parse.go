package servicemgr

// parse.go 轻量配置解析：词法切分 → 块树 → 站点数据组装。
//
// 仅提取站点总览所需信息（域名 / 监听端口 / 站点根目录 / 反代后端），
// 不做完整语法校验（完整解析见 sysconfig/configsync）。
// nginx 与 caddy 共用块树解析器，差异在各自的提取器中。

import (
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
)

// ngBlock 配置块（块名 + 参数 + 指令行 + 子块）。
type ngBlock struct {
	name   string
	args   []string
	lines  []string
	blocks []*ngBlock
}

// parseBlocks 将配置文本解析为块树。
// newlineSemicolon=true 时换行等价于指令结束（Caddyfile 语义）。
func parseBlocks(content string, newlineSemicolon bool) []*ngBlock {
	tokens := tokenizeConf(content, newlineSemicolon)
	root := &ngBlock{name: `root`}
	stack := []*ngBlock{root}
	var cur []string
	flush := func() {
		if len(cur) == 0 {
			return
		}
		top := stack[len(stack)-1]
		top.lines = append(top.lines, strings.Join(cur, ` `))
		cur = nil
	}
	for _, t := range tokens {
		switch t {
		case `{`:
			args := cur
			cur = nil
			name := ``
			if len(args) > 0 {
				name = strings.ToLower(args[0])
				args = args[1:]
			}
			b := &ngBlock{name: name, args: args}
			stack[len(stack)-1].blocks = append(stack[len(stack)-1].blocks, b)
			stack = append(stack, b)
		case `}`:
			flush()
			stack = stack[:len(stack)-1]
		case `;`:
			flush()
		default:
			cur = append(cur, t)
		}
	}
	flush()
	return root.blocks
}

// tokenizeConf 配置词法切分：剥离注释、引号内容作为整体、大括号与分号独立成 token。
func tokenizeConf(content string, newlineSemicolon bool) []string {
	out := []string{}
	i, n := 0, len(content)
	for i < n {
		c := content[i]
		switch c {
		case ' ', '\t', '\r':
			i++
		case '\n':
			if newlineSemicolon {
				out = append(out, `;`)
			}
			i++
		case '#':
			for i < n && content[i] != '\n' {
				i++
			}
		case '{', '}', ';':
			out = append(out, string(c))
			i++
		case '"', '\'':
			q := c
			i++
			start := i
			for i < n && content[i] != q {
				i++
			}
			out = append(out, content[start:i])
			if i < n {
				i++
			}
		default:
			start := i
			for i < n {
				ch := content[i]
				if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' ||
					ch == '{' || ch == '}' || ch == ';' || ch == '#' ||
					ch == '"' || ch == '\'' {
					break
				}
				i++
			}
			out = append(out, content[start:i])
		}
	}
	return out
}

// parseNativeSites 原生模式：主配置 + 站点片段解析。
func (s *Service) parseNativeSites(entry *servicemgrdata.Entry,
	cfg *servicemgrdata.ConfigInfo) []servicemgrdata.SiteInfo {
	content, source := s.nativeMainContent(cfg)
	if strings.Compare(entry.Name, `caddy`) == 0 {
		return parseCaddySites(content, source)
	}
	read := s.nativeIncludeReader(cfg)
	sites := parseNginxSitesWithIncludes(content, source, read)
	return append(sites, s.nativeFragments(cfg, read)...)
}

// parseDockerSites 容器模式：主配置 + 站点片段解析。
func (s *Service) parseDockerSites(entry *servicemgrdata.Entry,
	c *container.Summary, cfg *servicemgrdata.ConfigInfo) []servicemgrdata.SiteInfo {
	content, source := s.dockerMainContent(c, cfg)
	if strings.Compare(entry.Name, `caddy`) == 0 {
		return parseCaddySites(content, source)
	}
	read := s.dockerIncludeReader(c)
	sites := parseNginxSitesWithIncludes(content, source, read)
	return append(sites, s.dockerFragments(c, cfg, read)...)
}

// appendUnique 追加去重。
func appendUnique(list []string, value string) []string {
	value = strings.TrimSpace(value)
	if strings.Compare(value, ``) == 0 {
		return list
	}
	for _, v := range list {
		if strings.Compare(v, value) == 0 {
			return list
		}
	}
	return append(list, value)
}
