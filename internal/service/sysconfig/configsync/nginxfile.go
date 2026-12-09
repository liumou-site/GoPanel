package configsync

import (
	"strconv"
	"strings"
)

// nginxUpstream nginx upstream 负载均衡组
type nginxUpstream struct {
	Name    string   // upstream 名称
	Servers []string // 后端地址（host:port）
	Backups []string // 备份节点地址（server 带 backup 参数）
}

// parseNginxfile 解析 nginx.conf，提取 server 块中的反向代理规则。
// 支持：主配置文件与 include 片段混合、嵌套 location、upstream 组、
// 无 scheme 的 proxy_pass、变量与 $host 等场景。
//
// server_name 支持多个域名（a.com b.com），与 caddy 一样按统一规则
// 拆分为多个站点（域名 + location 路径命名），避免只取首个域名导致
// 其余域名的 location 记录丢失或命名错乱。
func parseNginxfile(content string) ([]ParsedSite, error) {
	blocks := parseNginxBlocks(content)
	upstreams := collectNginxUpstreams(blocks)
	sites := []ParsedSite{}
	walkNginxServers(blocks, upstreams, &sites)
	return sites, nil
}

// collectNginxUpstreams 递归收集全部 upstream 组（含嵌套定义）
func collectNginxUpstreams(blocks []*nginxBlock) map[string]*nginxUpstream {
	result := map[string]*nginxUpstream{}
	var walk func([]*nginxBlock)
	walk = func(items []*nginxBlock) {
		for _, b := range items {
			if strings.Compare(b.name, `upstream`) == 0 && len(b.args) > 0 {
				up := &nginxUpstream{Name: b.args[0], Servers: []string{}, Backups: []string{}}
				for _, item := range b.items {
					host, backup := nginxUpstreamServer(item)
					if strings.Compare(host, ``) == 0 {
						continue
					}
					if backup {
						up.Backups = append(up.Backups, host)
						continue
					}
					up.Servers = append(up.Servers, host)
				}
				result[up.Name] = up
			}
			walk(b.blocks)
		}
	}
	walk(blocks)
	return result
}

// walkNginxServers 递归查找 server 块（兼容 http 包裹与自定义片段）
func walkNginxServers(blocks []*nginxBlock, upstreams map[string]*nginxUpstream, sites *[]ParsedSite) {
	for _, b := range blocks {
		if strings.Compare(b.name, `server`) == 0 {
			*sites = append(*sites, nginxServerSites(b, upstreams)...)
			continue
		}
		walkNginxServers(b.blocks, upstreams, sites)
	}
}

// nginxServerSites 处理一个 server 块：按 server_name 的每个域名 × 每个 location 生成站点
func nginxServerSites(server *nginxBlock, upstreams map[string]*nginxUpstream) []ParsedSite {
	domains := []string{}
	listen := ``
	for _, item := range server.items {
		switch firstWord(item) {
		case `server_name`:
			domains = append(domains, nginxServerNames(item)...)
		case `listen`:
			// Listen 统一记录端口号，便于与 caddy2 的 listen 语义对齐
			listen = normalizeListen(strconv.Itoa(nginxListenPort(nginxDirectiveArgs(item))))
		}
	}
	if len(domains) == 0 {
		domains = []string{`localhost`}
	}
	sites := []ParsedSite{}
	for _, domain := range domains {
		walkNginxLocations(server.blocks, &nginxWalkCtx{Domain: domain, Listen: listen, Upstreams: upstreams}, &sites)
	}
	return sites
}

// nginxWalkCtx 递归遍历 nginx 配置块时携带的上下文（域名、监听端口与上游集合）
type nginxWalkCtx struct {
	Domain    string                    // 当前域名
	Listen    string                    // 监听端口
	Upstreams map[string]*nginxUpstream // upstream 组（按组名索引）
}

// walkNginxLocations 递归收集 location 块（支持 location 嵌套）
func walkNginxLocations(blocks []*nginxBlock, walk *nginxWalkCtx, sites *[]ParsedSite) {
	domain, listen, upstreams := walk.Domain, walk.Listen, walk.Upstreams
	for _, loc := range blocks {
		if strings.Compare(loc.name, `location`) != 0 {
			continue
		}
		if site := nginxLocationSite(loc, domain, listen, upstreams); site != nil {
			// 命名统一走 siteName（域名 + 非根路径）
			site.Name = siteName(site.Domain, site.Path, site.Listen)
			*sites = append(*sites, *site)
		}
		walkNginxLocations(loc.blocks, walk, sites)
	}
}

// nginxLocationSite 将一个 location 块渲染为站点（无 proxy_pass 则返回 nil）
func nginxLocationSite(loc *nginxBlock, domain, listen string, upstreams map[string]*nginxUpstream) *ParsedSite {
	target := ``
	for _, item := range loc.items {
		if strings.Compare(firstWord(item), `proxy_pass`) == 0 {
			target = nginxDirectiveArgs(item)
			break
		}
	}
	if strings.Compare(target, ``) == 0 {
		return nil
	}
	path := `/`
	if len(loc.args) > 0 {
		path = loc.args[0]
	}
	if strings.Compare(path, `=`) == 0 || strings.Compare(path, `^~`) == 0 || strings.Compare(path, `~`) == 0 || strings.Compare(path, `~*`) == 0 {
		if len(loc.args) > 1 {
			path = loc.args[1]
		}
	}
	dials := nginxProxyDials(target, upstreams)
	if len(dials) == 0 {
		return nil
	}
	return &ParsedSite{
		Domain:   domain,
		Listen:   listen,
		Path:     path,
		Upstream: dials,
	}
}

// nginxProxyDials 解析 proxy_pass 目标；指向 upstream 组时展开其节点
func nginxProxyDials(target string, upstreams map[string]*nginxUpstream) []string {
	target = strings.TrimSpace(strings.TrimSuffix(target, `;`))
	if strings.HasPrefix(target, `http://`) || strings.HasPrefix(target, `https://`) {
		target = target[strings.Index(target, `://`)+3:]
	}
	if !strings.Contains(target, `$`) {
		if up, ok := upstreams[target]; ok {
			// 主节点优先，其后追加 backup 节点，保证全部后端都被纳管
			dials := append([]string{}, up.Servers...)
			dials = append(dials, up.Backups...)
			if len(dials) > 0 {
				return dials
			}
			// 组内没有有效 server 行（如仅 keepalive）：按组名字面保留，避免丢失代理配置
		}
	}
	if strings.Compare(target, ``) == 0 {
		return nil
	}
	return []string{target}
}

// nginxDirectiveArgs 取指令行的参数部分（指令名之后的内容）
func nginxDirectiveArgs(item string) string {
	fields := strings.Fields(item)
	if len(fields) < 2 {
		return ``
	}
	return strings.Join(fields[1:], ` `)
}

// nginxServerNames 取 server_name 的全部域名（_ 与空值视为 localhost），
// 与 caddy 的 host 拆分策略保持一致：每个域名一个站点。
func nginxServerNames(item string) []string {
	fields := strings.Fields(nginxDirectiveArgs(item))
	hosts := make([]string, 0, len(fields))
	for _, field := range fields {
		if strings.Compare(field, `_`) == 0 || strings.Compare(field, ``) == 0 {
			continue
		}
		hosts = append(hosts, field)
	}
	if len(hosts) == 0 {
		return []string{`localhost`}
	}
	return hosts
}

// nginxUpstreamServer 解析 upstream 中的 server 行，返回地址与是否 backup
func nginxUpstreamServer(item string) (string, bool) {
	if strings.Compare(firstWord(item), `server`) != 0 {
		return ``, false
	}
	fields := strings.Fields(nginxDirectiveArgs(item))
	if len(fields) == 0 {
		return ``, false
	}
	backup := false
	for _, f := range fields[1:] {
		if strings.EqualFold(f, `backup`) {
			backup = true
		}
	}
	return fields[0], backup
}

// nginxListenPort 从 listen 指令中提取端口，缺省 80
func nginxListenPort(listen string) int {
	fields := strings.Fields(strings.TrimSuffix(strings.TrimSpace(listen), `;`))
	if len(fields) == 0 {
		return 80
	}
	address := fields[0]
	if i := strings.LastIndex(address, `:`); i >= 0 {
		address = address[i+1:]
	}
	port, err := strconv.Atoi(address)
	if err != nil {
		return 80
	}
	return port
}
