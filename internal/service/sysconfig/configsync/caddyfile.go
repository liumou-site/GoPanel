package configsync

import (
	"encoding/json"
	"fmt"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	// standard 注册全部内置指令（含 reverse_proxy），Caddyfile 适配器解析必需
	_ "github.com/caddyserver/caddy/v2/modules/standard"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/caddyconfig/httpcaddyfile"
	"go.uber.org/zap"
)

// caddyWalkCtx 递归遍历时携带的匹配上下文（域名、路径与监听端口）
type caddyWalkCtx struct {
	Host   string // 当前匹配域名
	Path   string // 当前匹配路径
	Listen string // 监听端口
}

// walkRoutesWithListen 同上，并透传 server 的 listen 端口（用于纯端口站点命名）
func walkRoutesWithListen(node interface{}, walk *caddyWalkCtx, out *[]ParsedSite) {
	host, path, listen := walk.Host, walk.Path, walk.Listen
	switch typed := node.(type) {
	case []interface{}:
		for _, item := range typed {
			walkRoutesWithListen(item, walk, out)
		}
	case map[string]interface{}:
		hosts, matchedPath := routeMatchContext(typed, host, path)
		if handler, ok := typed[`handler`].(string); ok && strings.Compare(handler, "reverse_proxy") == 0 {
			// 同一 route 可匹配多个域名（a.com, b.com），逐个生成站点
			for _, h := range hosts {
				site := ParsedSite{
					Name:     siteName(h, matchedPath, listen),
					Domain:   h,
					Listen:   normalizeListen(listen),
					Path:     matchedPath,
					Upstream: reverseProxyDials(typed),
				}
				*out = append(*out, site)
			}
			return
		}
		// 逐个域名下钻，保证同 route 内的多个域名都各自生成站点
		for _, key := range []string{`routes`, `handle`, `handlers`} {
			child, ok := typed[key]
			if !ok {
				continue
			}
			for _, h := range hosts {
				walkRoutesWithListen(child, &caddyWalkCtx{Host: h, Path: matchedPath, Listen: listen}, out)
			}
		}
	}
}

// routeMatchContext 读取 route/handle 的 match 上下文：域名列表与匹配路径
func routeMatchContext(node map[string]interface{}, host, path string) ([]string, string) {
	hosts := []string{host}
	if match, ok := node[`match`].([]interface{}); ok && len(match) > 0 {
		if m, ok := match[0].(map[string]interface{}); ok {
			if rawHosts, ok := m[`host`].([]interface{}); ok && len(rawHosts) > 0 {
				hosts = make([]string, 0, len(rawHosts))
				for _, raw := range rawHosts {
					if h, ok := raw.(string); ok && strings.Compare(h, ``) != 0 {
						hosts = append(hosts, h)
					}
				}
			}
			if paths, ok := m[`path`].([]interface{}); ok && len(paths) > 0 {
				if p, ok := paths[0].(string); ok && strings.Compare(p, ``) != 0 {
					path = p
				}
			}
		}
	}
	if len(hosts) == 0 {
		hosts = []string{host}
	}
	return hosts, path
}

// routeDialFingerprint 路由指纹：同一站点在多个端口下会生成多个 server（routes 完全相同），
// 据此在解析阶段去重，避免同一站点被重复导入
func routeDialFingerprint(routes interface{}) string {
	return fmt.Sprintf(`%v`, routes)
}

// reverseProxyDials 提取 reverse_proxy 的 upstream dial 列表
func reverseProxyDials(node map[string]interface{}) []string {
	dials := []string{}
	upstreams, ok := node[`upstreams`].([]interface{})
	if !ok {
		return dials
	}
	for _, up := range upstreams {
		if um, ok := up.(map[string]interface{}); ok {
			if dial, ok := um[`dial`].(string); ok && strings.Compare(dial, ``) != 0 {
				dials = append(dials, dial)
			}
		}
	}
	return dials
}

// parseCaddyfile 用 caddy2 的 Caddyfile 适配器解析配置，递归提取反向代理站点
func parseCaddyfile(content string) ([]ParsedSite, error) {
	adapter := caddyfile.Adapter{ServerType: httpcaddyfile.ServerType{}}
	cfgJSON, warnings, err := adapter.Adapt([]byte(content), nil)
	if err != nil {
		return nil, err
	}
	for _, w := range warnings {
		logger.Warn(`Caddyfile 解析警告`, zap.String(`file`, w.File), zap.String(`message`, w.Message))
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal(cfgJSON, &cfg); err != nil {
		return nil, fmt.Errorf(`解析 caddy2 配置输出失败: %w`, err)
	}
	sites := []ParsedSite{}
	apps, _ := cfg[`apps`].(map[string]interface{})
	httpApp, _ := apps[`http`].(map[string]interface{})
	servers, _ := httpApp[`servers`].(map[string]interface{})
	// 同一站点在地址里写了多个端口时，Caddy 会生成多个 server（共享同一份 routes），
	// 这里按 routes 指纹去重，避免同一站点被解析成多次
	seen := map[string]bool{}
	for _, serverRaw := range servers {
		server, _ := serverRaw.(map[string]interface{})
		if server == nil {
			continue
		}
		listen := serverListenPort(server)
		if routes, ok := server[`routes`]; ok {
			fingerprint := routeDialFingerprint(routes)
			if seen[fingerprint] {
				continue
			}
			seen[fingerprint] = true
			walkRoutesWithListen(routes, &caddyWalkCtx{Path: `/`, Listen: listen}, &sites)
		}
	}
	return sites, nil
}

// serverListenPort 读取 server.listen 的首个监听地址（如 :8080），多端口时取第一个
func serverListenPort(server map[string]interface{}) string {
	listens, ok := server[`listen`].([]interface{})
	if !ok || len(listens) == 0 {
		return ``
	}
	first, ok := listens[0].(string)
	if !ok {
		return ``
	}
	return first
}

// 支持的配置文件扩展名（caddy1 / caddy2 / nginx 通用）
var configFileSuffixes = []string{`.caddyfile`, `.caddy`, `.conf`}

// isCaddyfileName 判断是否为受支持的配置文件名：
// Caddyfile（无扩展名）、*.caddyfile、*.caddy，以及 nginx 常用的 *.conf
func isCaddyfileName(name string) bool {
	if strings.Compare(name, `Caddyfile`) == 0 || strings.Compare(name, `Caddyfile.`) == 0 {
		return true
	}
	lower := strings.ToLower(name)
	for _, suffix := range configFileSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// safeFileName 将代理名称转换为安全的文件名
func safeFileName(name string) string {
	replacer := strings.NewReplacer(`/`, `_`, `\`, `_`, `:`, `_`, `*`, `_`, `?`, `_`, `"`, `_`, `<`, `_`, `>`, `_`, `|`, `_`, ` `, `_`)
	name = replacer.Replace(strings.TrimSpace(name))
	if strings.Compare(name, ``) == 0 {
		name = `proxy`
	}
	return name
}

// dialAddressHost 从 dial 地址提取 host（去掉端口部分）
func dialAddressHost(dial string) string {
	if i := strings.LastIndex(dial, `:`); i >= 0 {
		return dial[:i]
	}
	return dial
}

// dialAddressPort 从 dial 地址提取端口，缺省 80
func dialAddressPort(dial string) int {
	if i := strings.LastIndex(dial, `:`); i >= 0 && i < len(dial)-1 {
		port := 0
		for _, ch := range dial[i+1:] {
			if ch < '0' || ch > '9' {
				return 80
			}
			port = port*10 + int(ch-'0')
		}
		return port
	}
	return 80
}
