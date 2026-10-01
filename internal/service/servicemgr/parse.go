package servicemgr

// parse.go 轻量配置解析：词法切分 → 块树 → 站点数据组装。
//
// 仅提取站点总览所需信息（域名 / 监听端口 / 站点根目录 / 反代后端），
// 不做完整语法校验（完整解析见 sysconfig/configsync）。
// nginx 与 caddy 共用块树解析器，差异在各自的提取器中。

import (
	"os"
	"strings"

	servicemgrdata "cnb.cool/liumou.site/GoPanel/internal/model/servicemgr"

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
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '\n':
			if newlineSemicolon {
				out = append(out, `;`)
			}
			i++
		case c == '#':
			for i < n && content[i] != '\n' {
				i++
			}
		case c == '{' || c == '}' || c == ';':
			out = append(out, string(c))
			i++
		case c == '"' || c == '\'':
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
	if entry.Name == `caddy` {
		return parseCaddySites(content, source)
	}
	sites := parseNginxSites(content, source)
	return append(sites, s.nativeFragments(cfg)...)
}

// parseDockerSites 容器模式：主配置 + 站点片段解析。
func (s *Service) parseDockerSites(entry *servicemgrdata.Entry,
	c *container.Summary, cfg *servicemgrdata.ConfigInfo) []servicemgrdata.SiteInfo {
	content, source := s.dockerMainContent(c, cfg)
	if entry.Name == `caddy` {
		return parseCaddySites(content, source)
	}
	sites := parseNginxSites(content, source)
	return append(sites, s.dockerFragments(c, cfg)...)
}

// nativeMainContent 读取原生模式首个可用主配置。
func (s *Service) nativeMainContent(cfg *servicemgrdata.ConfigInfo) (string, string) {
	for _, f := range cfg.Files {
		if !f.Available {
			continue
		}
		data, err := os.ReadFile(s.hostReadablePath(f.Path))
		if err == nil {
			return string(data), f.Path
		}
	}
	return ``, ``
}

// dockerMainContent 读取容器模式主配置（宿主机映射优先，Docker API 兜底）。
func (s *Service) dockerMainContent(c *container.Summary,
	cfg *servicemgrdata.ConfigInfo) (string, string) {
	for _, f := range cfg.Files {
		if f.HostPath != `` {
			if data, err := os.ReadFile(s.hostReadablePath(f.HostPath)); err == nil {
				return string(data), f.Path
			}
		}
		if data, err := s.readViaDockerAPI(c.ID, f.Path); err == nil {
			return string(data), f.Path
		}
	}
	return ``, ``
}

// nativeFragments 读取原生模式站点目录片段并解析。
func (s *Service) nativeFragments(cfg *servicemgrdata.ConfigInfo) []servicemgrdata.SiteInfo {
	out := []servicemgrdata.SiteInfo{}
	count := 0
	for _, d := range cfg.SiteDirs {
		for _, name := range d.Files {
			if count >= maxSiteParseFiles {
				return out
			}
			logical := d.Path + `/` + name
			data, err := os.ReadFile(s.hostReadablePath(logical))
			if err != nil {
				continue
			}
			out = append(out, parseNginxSites(string(data), logical)...)
			count++
		}
	}
	return out
}

// dockerFragments 读取容器模式站点目录片段并解析。
func (s *Service) dockerFragments(c *container.Summary,
	cfg *servicemgrdata.ConfigInfo) []servicemgrdata.SiteInfo {
	out := []servicemgrdata.SiteInfo{}
	count := 0
	for _, d := range cfg.SiteDirs {
		for _, name := range d.Files {
			if count >= maxSiteParseFiles {
				return out
			}
			logical := d.Path + `/` + name
			data, _, _, err := s.readDockerFile(c, logical)
			if err != nil {
				continue
			}
			out = append(out, parseNginxSites(string(data), logical)...)
			count++
		}
	}
	return out
}

// appendUnique 追加去重。
func appendUnique(list []string, value string) []string {
	value = strings.TrimSpace(value)
	if value == `` {
		return list
	}
	for _, v := range list {
		if v == value {
			return list
		}
	}
	return append(list, value)
}
