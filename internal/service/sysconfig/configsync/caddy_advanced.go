// caddy_advanced.go 结构化高级配置 → Caddyfile 指令渲染。
//
// Caddy 按内置指令顺序自动排序（map/header/redir/rewrite/respond/encode/
// request_body 均先于 reverse_proxy / file_server 执行），输出顺序仅为可读性。
// 命名匹配器 / map 占位符带站点后缀，避免同地址多站点块合并时互相覆盖。
package configsync

import (
	"fmt"
	"net"
	"regexp"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webengine"
)

// caddyAdvancedLines 高级配置的站点块级指令（不含 tls / SPA / reverse_proxy，
// 三者分别由 tlsLine、renderStatic、caddyReverseProxy 消费）。
func caddyAdvancedLines(adv *webengine.Advanced, sfx string) string {
	var sb strings.Builder
	if adv.ProxyTuningActive() {
		if size := caddyBodySize(adv.ProxyTuning.ClientMaxBodySize); len(size) != 0 {
			fmt.Fprintf(&sb, "\trequest_body {\n\t\tmax_size %s\n\t}\n", size)
		}
	}
	if adv.GzipActive() {
		if adv.Gzip.MinLength > 0 {
			fmt.Fprintf(&sb, "\tencode gzip {\n\t\tminimum_length %d\n\t}\n", adv.Gzip.MinLength)
		} else {
			sb.WriteString("\tencode gzip\n")
		}
	}
	if adv.HSTSActive() {
		fmt.Fprintf(&sb, "\theader Strict-Transport-Security %s\n", quoteCaddyToken(hstsValue(adv.HSTS)))
	}
	if adv.CORSActive() {
		sb.WriteString(caddyCORSLines(adv.CORS, sfx))
	}
	if adv.IPACLActive() {
		sb.WriteString(caddyIPACLLines(adv.IPACL, sfx))
	}
	if adv.HotlinkActive() {
		sb.WriteString(caddyHotlinkLines(adv.Hotlink, sfx))
	}
	if adv.RedirectsActive() {
		for _, rule := range adv.Redirects.Rules {
			sb.WriteString(caddyRedirectLine(rule))
		}
	}
	if adv.RewriteActive() {
		for _, rule := range adv.Rewrite.Rules {
			fmt.Fprintf(&sb, "\trewrite %s %s\n", rule.Pattern, quoteCaddyToken(rule.Target))
		}
	}
	return sb.String()
}

// caddyBodySize nginx 风格请求体上限（50m/1g/1024k/字节）→ Caddy 尺寸（50MB）。
func caddyBodySize(size string) string {
	size = strings.TrimSpace(size)
	if len(size) == 0 {
		return ``
	}
	units := map[byte]string{'k': `KB`, 'm': `MB`, 'g': `GB`}
	last := size[len(size)-1]
	if unit, ok := units[lowerByte(last)]; ok {
		return size[:len(size)-1] + unit
	}
	return size
}

// lowerByte ASCII 小写化（尺寸单位 k/m/g 大小写等价）。
func lowerByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

// caddyCORSLines CORS：多来源经 map 按请求 Origin 精确回写（空值时 Caddy
// 删除该头），OPTIONS 预检直接 204（header 指令先于 respond，预检应答带头）。
func caddyCORSLines(c *webengine.CORSConfig, sfx string) string {
	var sb strings.Builder
	if corsSingleWildcard(c) {
		sb.WriteString("\theader Access-Control-Allow-Origin *\n")
	} else {
		fmt.Fprintf(&sb, "\tmap {http.request.header.origin} {cors_origin_%s} {\n\t\tdefault \"\"\n", sfx)
		for _, origin := range c.Origins {
			if origin == `*` {
				continue
			}
			fmt.Fprintf(&sb, "\t\t%s %s\n", quoteCaddyToken(origin), quoteCaddyToken(origin))
		}
		sb.WriteString("\t}\n")
		fmt.Fprintf(&sb, "\theader Access-Control-Allow-Origin {cors_origin_%s}\n", sfx)
	}
	if len(c.Methods) > 0 {
		fmt.Fprintf(&sb, "\theader Access-Control-Allow-Methods %s\n", quoteCaddyToken(strings.Join(c.Methods, `, `)))
	}
	if len(c.Headers) > 0 {
		fmt.Fprintf(&sb, "\theader Access-Control-Allow-Headers %s\n", quoteCaddyToken(strings.Join(c.Headers, `, `)))
	}
	if len(c.ExposeHeaders) > 0 {
		fmt.Fprintf(&sb, "\theader Access-Control-Expose-Headers %s\n", quoteCaddyToken(strings.Join(c.ExposeHeaders, `, `)))
	}
	if c.Credentials {
		sb.WriteString("\theader Access-Control-Allow-Credentials \"true\"\n")
	}
	if c.MaxAge > 0 {
		fmt.Fprintf(&sb, "\theader Access-Control-Max-Age \"%d\"\n", c.MaxAge)
	}
	fmt.Fprintf(&sb, "\t@cors_preflight_%s {\n\t\tmethod OPTIONS\n\t\theader Access-Control-Request-Method *\n\t}\n", sfx)
	fmt.Fprintf(&sb, "\trespond @cors_preflight_%s 204\n", sfx)
	return sb.String()
}

// caddyIPACLLines IP 黑白名单（白名单用 not remote_ip 反向匹配）。
func caddyIPACLLines(c *webengine.IPACLConfig, sfx string) string {
	items := make([]string, 0, len(c.List))
	for _, item := range c.List {
		items = append(items, strings.TrimSpace(item))
	}
	var sb strings.Builder
	if c.Mode == `allow` {
		fmt.Fprintf(&sb, "\t@ipacl_other_%s {\n\t\tnot remote_ip %s\n\t}\n", sfx, strings.Join(items, ` `))
		fmt.Fprintf(&sb, "\trespond @ipacl_other_%s 403\n", sfx)
	} else {
		fmt.Fprintf(&sb, "\t@ipacl_deny_%s {\n\t\tremote_ip %s\n\t}\n", sfx, strings.Join(items, ` `))
		fmt.Fprintf(&sb, "\trespond @ipacl_deny_%s 403\n", sfx)
	}
	return sb.String()
}

// caddyHotlinkLines 防盗链：后缀路径 + Referer 不匹配允许来源 → 403。
// 不允许空 Referer 时追加非空断言（空 Referer 也拦截）。
func caddyHotlinkLines(c *webengine.HotlinkConfig, sfx string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "\t@hotlink_bad_%s {\n", sfx)
	paths := make([]string, 0, len(c.Extensions))
	for _, ext := range c.Extensions {
		paths = append(paths, `*.`+ext)
	}
	fmt.Fprintf(&sb, "\t\tpath %s\n", strings.Join(paths, ` `))
	fmt.Fprintf(&sb, "\t\tnot header_regexp Referer %s\n", caddyHotlinkRefererRegex(c.Allowed))
	if !c.AllowEmpty {
		sb.WriteString("\t\theader_regexp Referer .+\n")
	}
	sb.WriteString("\t}\n")
	fmt.Fprintf(&sb, "\trespond @hotlink_bad_%s 403\n", sfx)
	return sb.String()
}

// caddyHotlinkRefererRegex 允许来源 → Referer 完整 URL 正则（多来源合并 alternation）。
// *.example.com 匹配裸域与任意子域（与 nginx valid_referers 通配语义对齐）。
func caddyHotlinkRefererRegex(allowed []string) string {
	parts := make([]string, 0, len(allowed))
	for _, entry := range allowed {
		if net.ParseIP(entry) != nil {
			parts = append(parts, regexp.QuoteMeta(entry))
			continue
		}
		host := regexp.QuoteMeta(strings.TrimPrefix(entry, `*.`))
		if strings.HasPrefix(entry, `*.`) {
			host = `([A-Za-z0-9-]+\.)*` + host
		}
		parts = append(parts, host)
	}
	return `^https?://(` + strings.Join(parts, `|`) + `)(:[0-9]+)?(/.*)?$`
}

// caddyRedirectLine 重定向规则 → redir（来源前缀通配；keep_uri 追加 {uri}，
// 与 nginx $request_uri 同口径：原始路径 + 查询串）。
func caddyRedirectLine(rule webengine.RedirectRule) string {
	matcher := rule.From + `*`
	if rule.From == `/` {
		matcher = `*`
	}
	to := rule.To
	if rule.KeepURI {
		to += `{uri}`
	}
	return fmt.Sprintf("\tredir %s %s %d\n", matcher, quoteCaddyToken(to), rule.Code)
}

// caddyReverseProxy reverse_proxy 指令：无调优且轮询时内联；否则块形式
// （lb_policy / transport http 超时 / flush_interval）。
func caddyReverseProxy(dialList string, lb proxydata.LoadBalance, adv *webengine.Advanced, indent string) string {
	lbName := caddyLBPolicyName(lb)
	if !adv.ProxyTuningActive() && len(lbName) == 0 {
		return indent + `reverse_proxy ` + dialList + "\n"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%sreverse_proxy %s {\n", indent, dialList)
	if len(lbName) != 0 {
		fmt.Fprintf(&sb, "%s\tlb_policy %s\n", indent, lbName)
	}
	if adv.ProxyTuningActive() {
		c := adv.ProxyTuning
		if c.ConnectTimeout > 0 || c.SendTimeout > 0 || c.ReadTimeout > 0 {
			fmt.Fprintf(&sb, "%s\ttransport http {\n", indent)
			if c.ConnectTimeout > 0 {
				fmt.Fprintf(&sb, "%s\t\tdial_timeout %ds\n", indent, c.ConnectTimeout)
			}
			if c.ReadTimeout > 0 {
				fmt.Fprintf(&sb, "%s\t\tread_timeout %ds\n", indent, c.ReadTimeout)
			}
			if c.SendTimeout > 0 {
				fmt.Fprintf(&sb, "%s\t\twrite_timeout %ds\n", indent, c.SendTimeout)
			}
			fmt.Fprintf(&sb, "%s\t}\n", indent)
		}
		if !c.IsBuffering() {
			fmt.Fprintf(&sb, "%s\tflush_interval -1\n", indent)
		}
	}
	sb.WriteString(indent + "}\n")
	return sb.String()
}

// caddyLBPolicyName 负载均衡策略 → Caddy lb_policy 名（轮询返回空，不输出指令）。
func caddyLBPolicyName(lb proxydata.LoadBalance) string {
	switch lb {
	case proxydata.LoadBalanceIPHash:
		return `ip_hash`
	case proxydata.LoadBalanceLeastConn:
		return `least_conn`
	case proxydata.LoadBalanceRandom:
		return `random`
	default:
		return ``
	}
}

// caddyTLSProtocols TLS 协议版本 → Caddy tls protocols 参数（tls1.2 / tls1.3）。
func caddyTLSProtocols(protocols []string) string {
	mapped := make([]string, 0, len(protocols))
	for _, p := range protocols {
		mapped = append(mapped, strings.ToLower(strings.ReplaceAll(p, `TLSv`, `tls`)))
	}
	return strings.Join(mapped, ` `)
}
