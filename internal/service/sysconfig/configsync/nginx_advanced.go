// nginx_advanced.go 结构化高级配置 → nginx 系指令渲染。
//
// 分四个插入位：
//   - http 上下文（站点文件顶部，conf.d 由主配置 http{} include）：WebSocket
//     升级 map、CORS 多来源 map——变量名带站点后缀避免跨站冲突；
//   - server 块级：压缩 / HSTS / TLS / IP 名单 / 重定向 / 重写 / CORS 头 / 防盗链；
//   - location 块级：代理调优（仅反代 / 子网站）；
//   - 追加 server 块：HTTPS 强制跳转的 80 端口监听。
//
// 结构化指令在前、专家模式 ExtraConfig 在后、WAF 最后（调用方保证顺序）。
package configsync

import (
	"fmt"
	"regexp"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webengine"
)

// nginxWSMap 通用反代布局的 WebSocket 升级 map（http 上下文）。
// 修复通用渲染缺升级头的问题：非 WS 请求 Connection 归一为 close，
// WS 请求升级为 upgrade（1Panel 布局片段自带升级头，不走本 map）。
func nginxWSMap(sfx string) string {
	return fmt.Sprintf("map $http_upgrade $connection_upgrade_%s {\n\tdefault upgrade;\n\t'' close;\n}\n\n", sfx)
}

// nginxWSLocationLines 通用反代 location 内的 WebSocket 升级头。
func nginxWSLocationLines(sfx string) string {
	return "\t\tproxy_http_version 1.1;\n" +
		"\t\tproxy_set_header Upgrade $http_upgrade;\n" +
		fmt.Sprintf("\t\tproxy_set_header Connection $connection_upgrade_%s;\n", sfx)
}

// nginxAdvancedTop 高级配置的 http 上下文指令（CORS 多来源 map）。
func nginxAdvancedTop(adv *webengine.Advanced, sfx string) string {
	if !adv.CORSActive() || corsSingleWildcard(adv.CORS) {
		return ``
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "map $http_origin $cors_origin_%s {\n\tdefault \"\";\n", sfx)
	for _, origin := range adv.CORS.Origins {
		if origin == `*` {
			continue
		}
		fmt.Fprintf(&sb, "\t%s %s;\n", quoteNginxToken(origin), quoteNginxToken(origin))
	}
	sb.WriteString("}\n\n")
	return sb.String()
}

// corsSingleWildcard 来源是否仅为 *（无需 map，直接回写通配）。
func corsSingleWildcard(c *webengine.CORSConfig) bool {
	return len(c.Origins) == 1 && c.Origins[0] == `*`
}

// nginxAdvancedServer 高级配置的 server 块级指令（含静态站点的 location 块）。
func nginxAdvancedServer(adv *webengine.Advanced, sfx string, ssl bool, siteType proxydata.SiteType) string {
	var sb strings.Builder
	if adv.IPACLActive() {
		sb.WriteString(nginxIPACLLines(adv.IPACL))
	}
	if adv.GzipActive() {
		sb.WriteString("\tgzip on;\n")
		if adv.Gzip.MinLength > 0 {
			fmt.Fprintf(&sb, "\tgzip_min_length %d;\n", adv.Gzip.MinLength)
		}
		if types := strings.TrimSpace(adv.Gzip.Types); len(types) != 0 {
			fmt.Fprintf(&sb, "\tgzip_types %s;\n", safeConfigValue(types))
		}
	}
	if ssl && adv.TLSOptionsActive() {
		fmt.Fprintf(&sb, "\tssl_protocols %s;\n", strings.Join(adv.TLSOptions.Protocols, ` `))
		if ciphers := strings.TrimSpace(adv.TLSOptions.Ciphers); len(ciphers) != 0 {
			fmt.Fprintf(&sb, "\tssl_ciphers %s;\n", quoteNginxToken(safeConfigValue(ciphers)))
		}
	}
	if ssl && adv.HSTSActive() {
		fmt.Fprintf(&sb, "\tadd_header Strict-Transport-Security %s always;\n",
			quoteNginxToken(hstsValue(adv.HSTS)))
	}
	if adv.CORSActive() {
		sb.WriteString(nginxCORSLines(adv.CORS, sfx))
	}
	if adv.RedirectsActive() {
		for _, rule := range adv.Redirects.Rules {
			sb.WriteString(nginxRedirectRewrite(rule))
		}
	}
	if adv.RewriteActive() {
		for _, rule := range adv.Rewrite.Rules {
			flag := rule.Flag
			if len(flag) == 0 {
				flag = `last`
			}
			fmt.Fprintf(&sb, "\trewrite %s %s %s;\n", rule.Pattern, rule.Target, flag)
		}
	}
	if siteType == proxydata.SiteTypeStatic {
		if adv.RewriteActive() && adv.Rewrite.SPA {
			sb.WriteString("\tlocation / {\n\t\ttry_files $uri $uri/ /index.html;\n\t}\n")
		}
		if adv.HotlinkActive() {
			sb.WriteString(nginxHotlinkLocation(adv.Hotlink))
		}
	}
	return sb.String()
}

// hstsValue 组装 Strict-Transport-Security 头值（两引擎共用）。
func hstsValue(c *webengine.HSTSConfig) string {
	value := fmt.Sprintf("max-age=%d", c.MaxAge)
	if c.IncludeSubdomains {
		value += `; includeSubDomains`
	}
	if c.Preload {
		value += `; preload`
	}
	return value
}

// nginxIPACLLines IP 黑白名单（allow 模式末尾 deny all 收口）。
func nginxIPACLLines(c *webengine.IPACLConfig) string {
	var sb strings.Builder
	for _, item := range c.List {
		item = strings.TrimSpace(item)
		if c.Mode == `allow` {
			fmt.Fprintf(&sb, "\tallow %s;\n", item)
		} else {
			fmt.Fprintf(&sb, "\tdeny %s;\n", item)
		}
	}
	if c.Mode == `allow` {
		sb.WriteString("\tdeny all;\n")
	}
	return sb.String()
}

// nginxCORSLines CORS 响应头 + OPTIONS 预检应答。
// 多来源经 http 上下文 map 按请求 Origin 精确回写（空值时 nginx 不输出该头）；
// add_header 带 always，204 预检应答同样携带（if 块未定义自己的 add_header，
// 按 nginx 继承规则沿用 server 级头集合）。
func nginxCORSLines(c *webengine.CORSConfig, sfx string) string {
	var sb strings.Builder
	origin := `*`
	if !corsSingleWildcard(c) {
		origin = `$cors_origin_` + sfx
	}
	fmt.Fprintf(&sb, "\tadd_header Access-Control-Allow-Origin %s always;\n", origin)
	if len(c.Methods) > 0 {
		fmt.Fprintf(&sb, "\tadd_header Access-Control-Allow-Methods %s always;\n",
			quoteNginxToken(strings.Join(c.Methods, `, `)))
	}
	if len(c.Headers) > 0 {
		fmt.Fprintf(&sb, "\tadd_header Access-Control-Allow-Headers %s always;\n",
			quoteNginxToken(strings.Join(c.Headers, `, `)))
	}
	if len(c.ExposeHeaders) > 0 {
		fmt.Fprintf(&sb, "\tadd_header Access-Control-Expose-Headers %s always;\n",
			quoteNginxToken(strings.Join(c.ExposeHeaders, `, `)))
	}
	if c.Credentials {
		sb.WriteString("\tadd_header Access-Control-Allow-Credentials \"true\" always;\n")
	}
	if c.MaxAge > 0 {
		fmt.Fprintf(&sb, "\tadd_header Access-Control-Max-Age \"%d\" always;\n", c.MaxAge)
	}
	sb.WriteString("\tif ($request_method = OPTIONS) {\n\t\treturn 204;\n\t}\n")
	return sb.String()
}

// nginxRedirectRewrite 重定向规则 → server 级 rewrite。
// keep_uri 追加原始请求 URI（$request_uri 含路径与查询串，与 Caddy {uri} 同口径）。
func nginxRedirectRewrite(rule webengine.RedirectRule) string {
	pattern := `^(/.*)?$`
	if rule.From != `/` {
		pattern = `^` + regexp.QuoteMeta(rule.From) + `(/.*)?$`
	}
	to := rule.To
	if rule.KeepURI {
		to += `$request_uri`
	}
	flag := `permanent`
	if rule.Code == 302 {
		flag = `redirect`
	}
	return fmt.Sprintf("\trewrite %s %s %s;\n", pattern, to, flag)
}

// nginxHotlinkLocation 防盗链 location（静态资源后缀匹配，优先于前缀 location）。
func nginxHotlinkLocation(c *webengine.HotlinkConfig) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "\tlocation ~* \\.(%s)$ {\n", strings.Join(c.Extensions, `|`))
	referers := `server_names`
	if c.AllowEmpty {
		referers = `none blocked ` + referers
	}
	for _, domain := range c.Allowed {
		referers += ` ` + safeConfigValue(domain)
	}
	fmt.Fprintf(&sb, "\t\tvalid_referers %s;\n", referers)
	sb.WriteString("\t\tif ($invalid_referer) {\n\t\t\treturn 403;\n\t\t}\n\t}\n")
	return sb.String()
}

// nginxAdvancedLocation 代理调优的 location 级指令（仅反代 / 子网站）。
func nginxAdvancedLocation(adv *webengine.Advanced) string {
	if adv == nil || !adv.ProxyTuningActive() {
		return ``
	}
	c := adv.ProxyTuning
	var sb strings.Builder
	if c.ConnectTimeout > 0 {
		fmt.Fprintf(&sb, "\t\tproxy_connect_timeout %ds;\n", c.ConnectTimeout)
	}
	if c.SendTimeout > 0 {
		fmt.Fprintf(&sb, "\t\tproxy_send_timeout %ds;\n", c.SendTimeout)
	}
	if c.ReadTimeout > 0 {
		fmt.Fprintf(&sb, "\t\tproxy_read_timeout %ds;\n", c.ReadTimeout)
	}
	if size := strings.TrimSpace(c.ClientMaxBodySize); len(size) != 0 {
		fmt.Fprintf(&sb, "\t\tclient_max_body_size %s;\n", size)
	}
	if !c.IsBuffering() {
		sb.WriteString("\t\tproxy_buffering off;\n")
	}
	return sb.String()
}

// nginxHTTPSRedirectServer HTTPS 强制跳转的追加 server 块（80 端口 301）。
// 主监听非 443 时跳转目标带端口，保证跳到实际提供 HTTPS 的监听。
func nginxHTTPSRedirectServer(proxy *proxydata.ReverseProxy, adv *webengine.Advanced, ssl bool) string {
	if !ssl || !adv.HTTPSRedirectActive() {
		return ``
	}
	portSuffix := ``
	if proxy.ListenPort > 0 && proxy.ListenPort != 443 {
		portSuffix = fmt.Sprintf(":%d", proxy.ListenPort)
	}
	var sb strings.Builder
	sb.WriteString("\nserver {\n\tlisten 80;\n")
	if d := safeConfigValue(strings.TrimSpace(proxy.Domain)); len(d) != 0 {
		fmt.Fprintf(&sb, "\tserver_name %s;\n", d)
	} else {
		sb.WriteString("\tserver_name _;\n")
	}
	fmt.Fprintf(&sb, "\treturn 301 https://$host%s$request_uri;\n}\n", portSuffix)
	return sb.String()
}
