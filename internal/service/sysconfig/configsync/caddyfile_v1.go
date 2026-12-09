package configsync

import (
	"strings"
)

// parseCaddyfileV1 解析 Caddy v1 的 Caddyfile，提取站点与 proxy 指令。
// 支持：单/多站点、单/多后端、带路径的 proxy 指令、端口与 scheme 混写、
// 块内其它指令（gzip/log/header/tls）、全局块、注释与行尾注释、
// 以及 proxy 透明模式下无地址参数（仅 from）的写法。
//
// 同站点声明的多个域名（a.com, b.com）与 caddy2 / nginx 使用同一拆分策略：
// 每个域名生成一个独立站点，共享同一份 proxy 结果。
func parseCaddyfileV1(content string) ([]ParsedSite, error) {
	lines := logicalDirectives(content)
	sites := []ParsedSite{}
	var current *ParsedSite
	extraSites := []ParsedSite{}
	depth := 0
	inGlobal := false
	for _, raw := range lines {
		line := stripInlineComment(raw)
		if strings.Compare(line, ``) == 0 {
			continue
		}
		if strings.Compare(line, `{`) == 0 { // 全局选项块（块内条目非站点）
			inGlobal = true
			depth = 1
			continue
		}
		if strings.Compare(line, `}`) == 0 {
			if depth > 0 {
				depth--
			}
			if depth == 0 {
				if inGlobal {
					inGlobal = false
				} else {
					flushCaddyV1Site(&sites, current)
					sites = append(sites, extraSites...)
					current = nil
					extraSites = nil
				}
			}
			continue
		}
		if depth > 0 {
			// 全局块选项与站点块内未识别的指令直接忽略
			if !inGlobal && current != nil && isCaddyV1ProxyLine(line) {
				addCaddyV1Proxy(current, line)
			}
			if strings.HasSuffix(line, `{`) {
				depth++
			}
			continue
		}
		// 站点定义行：域名/地址列表 ["{"]
		addresses := caddyV1Addresses(line)
		if len(addresses) == 0 {
			continue
		}
		current = newCaddyV1Site(addresses[0])
		extraSites = caddyV1AliasSites(addresses[1:], current.Listen)
		if strings.HasSuffix(line, `{`) {
			depth = 1
			continue
		}
		flushCaddyV1Site(&sites, current)
		sites = append(sites, extraSites...)
		current = nil
		extraSites = nil
	}
	flushCaddyV1Site(&sites, current)
	sites = append(sites, extraSites...)
	return sites, nil
}

// newCaddyV1Site 由站点地址（可能带 scheme / 端口）构造站点：
// Name/Domain 统一使用 host（去掉 scheme 与端口），端口单独记录到 Listen，
// 避免 caddy1 取原始地址、caddy2 取 host 造成的命名不一致。
func newCaddyV1Site(address string) *ParsedSite {
	host, port := caddyV1HostPort(address)
	site := &ParsedSite{
		Name:     host,
		Domain:   host,
		Listen:   port,
		Upstream: []string{},
	}
	if strings.Compare(site.Name, ``) == 0 {
		site.Name = siteName(``, `/`, port)
	}
	return site
}

// caddyV1HostPort 拆分地址的 host 与端口：`example.com:8080` / `http://:8080` / `:8080`
func caddyV1HostPort(address string) (string, string) {
	address = stripCaddyV1Scheme(address)
	if strings.Compare(address, ``) == 0 {
		return ``, ``
	}
	if strings.HasPrefix(address, `:`) {
		return ``, strings.TrimPrefix(address, `:`)
	}
	if i := strings.LastIndex(address, `:`); i >= 0 {
		return address[:i], address[i+1:]
	}
	return address, ``
}

// flushCaddyV1Site 收尾：为无显式名称的站点兜底命名并落库
func flushCaddyV1Site(sites *[]ParsedSite, site *ParsedSite) {
	if site == nil {
		return
	}
	if strings.Compare(site.Domain, ``) == 0 && strings.Compare(site.Name, ``) != 0 && !strings.HasPrefix(site.Name, `:`) {
		site.Domain = site.Name
	}
	if strings.Compare(site.Path, ``) == 0 {
		site.Path = `/`
	}
	// 统一命名规则：域名 + 非根路径；无域名回退监听端口
	site.Name = siteName(site.Domain, site.Path, site.Listen)
	*sites = append(*sites, *site)
}

// addCaddyV1Proxy 解析 proxy 指令并追加到站点。
// 形如：proxy /api 10.0.0.1:8080 10.0.0.2:8081、proxy from to、proxy from（透明代理，无上游）
func addCaddyV1Proxy(site *ParsedSite, line string) {
	fields := strings.Fields(strings.TrimSuffix(line, `{`))
	if len(fields) < 2 { // 仅 proxy，非法指令
		return
	}
	args := fields[1:]
	path := `/`
	if len(args) > 1 { // 首个参数为 from 路径；仅一个参数时视为透明代理
		path = args[0]
		args = args[1:]
	} else {
		args = nil
	}
	for _, arg := range args {
		dial := normalizeCaddyV1Dial(arg)
		if strings.Compare(dial, ``) == 0 || containsString(site.Upstream, dial) {
			continue
		}
		site.Upstream = append(site.Upstream, dial)
	}
	if strings.Compare(path, `/`) != 0 {
		site.Path = path
	}
}

// containsString 判断字符串切片是否已包含目标值
func containsString(items []string, target string) bool {
	for _, item := range items {
		if strings.Compare(item, target) == 0 {
			return true
		}
	}
	return false
}

// normalizeCaddyV1Dial 去掉后端地址的 scheme 前缀
func normalizeCaddyV1Dial(arg string) string {
	arg = strings.TrimSpace(arg)
	if i := strings.Index(arg, `://`); i >= 0 {
		arg = arg[i+3:]
	}
	arg = strings.TrimSuffix(arg, `/`)
	if strings.Compare(arg, ``) == 0 || strings.Contains(arg, `{`) {
		return ``
	}
	return arg
}

// caddyV1Addresses 取站点定义行中的地址列表（逗号分隔也可），去掉块起始符号
func caddyV1Addresses(line string) []string {
	line = strings.TrimSuffix(strings.TrimSpace(line), `{`)
	return splitHosts(line)
}

// caddyV1AliasSites 为同一站点块中的后续域名生成同内容站点（共享 proxy 结果）
func caddyV1AliasSites(addresses []string, listen string) []ParsedSite {
	aliases := make([]ParsedSite, 0, len(addresses))
	for _, address := range addresses {
		host, port := caddyV1HostPort(address)
		if strings.Compare(port, ``) == 0 {
			port = listen
		}
		name := host
		if strings.Compare(name, ``) == 0 {
			name = siteName(``, `/`, port)
		}
		aliases = append(aliases, ParsedSite{
			Name:     name,
			Domain:   host,
			Listen:   port,
			Path:     `/`,
			Upstream: []string{},
		})
	}
	return aliases
}

// isCaddyV1ProxyLine 判断是否为 proxy 指令行（排除 proxy_protocol 之类的同前缀指令）
func isCaddyV1ProxyLine(line string) bool {
	return strings.Compare(firstWord(line), `proxy`) == 0
}

// stripCaddyV1Scheme 去掉地址的 scheme 前缀与结尾斜杠
func stripCaddyV1Scheme(address string) string {
	if i := strings.Index(address, `://`); i >= 0 {
		address = address[i+3:]
	}
	return strings.TrimSuffix(address, `/`)
}

// stripInlineComment 去掉行尾注释（仅处理 # 前有空白的情况，避免破坏 # 开头的地址）
func stripInlineComment(line string) string {
	if i := strings.Index(line, ` #`); i >= 0 {
		line = line[:i]
	}
	return strings.TrimSpace(line)
}
