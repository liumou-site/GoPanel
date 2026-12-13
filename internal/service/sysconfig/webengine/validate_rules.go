// validate_rules.go 路由 / 性能类能力参数校验：重写、重定向、CORS、防盗链、代理调优。
package webengine

import (
	"net"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

// validateRewrite 伪静态：SPA 仅静态站；规则按引擎区分（nginx 正则 / Caddy 精确路径）。
func validateRewrite(c *RewriteConfig, e Engine, t proxydata.SiteType) error {
	if c.SPA && t != proxydata.SiteTypeStatic {
		return advErr(`SPA 回退仅适用于静态网站`)
	}
	for _, rule := range c.Rules {
		if err := validateRewriteRule(rule, e); err != nil {
			return err
		}
	}
	return nil
}

// validateRewriteRule 单条重写规则。
func validateRewriteRule(rule RewriteRule, e Engine) error {
	pattern := strings.TrimSpace(rule.Pattern)
	if len(pattern) == 0 {
		return advErr(`重写规则的匹配表达式不能为空`)
	}
	if e.IsNginx() {
		// nginx rewrite 的正则允许 {} 量词，但拒绝空白与配置分隔符
		if strings.ContainsAny(pattern, " \t\r\n\x00;\"'#`") {
			return advErr(`重写规则 %q 含空白或配置分隔符`, pattern)
		}
		switch rule.Flag {
		case ``, `last`, `break`, `redirect`, `permanent`:
		default:
			return advErr(`重写标志 %q 不受支持（last / break / redirect / permanent）`, rule.Flag)
		}
	} else {
		// Caddy 的 rewrite 按路径匹配器工作：仅支持普通路径的内部重写
		if !strings.HasPrefix(pattern, `/`) || strings.ContainsAny(pattern, "^$()[]{}*+?|\\ \t\r\n\x00;\"'#`") {
			return advErr(`Caddy 仅支持精确路径的重写规则（如 /old.html），正则表达式 %q 请改用 nginx 系目标或专家模式`, pattern)
		}
		if rule.Flag != `` && rule.Flag != `last` {
			return advErr(`Caddy 重写仅支持内部重写，标志 %q 请留空`, rule.Flag)
		}
	}
	target := strings.TrimSpace(rule.Target)
	if len(target) == 0 {
		return advErr(`重写规则的目标地址不能为空`)
	}
	if containsStrictUnsafe(target) || strings.Contains(target, ` `) {
		return advErr(`重写目标 %q 含非法字符`, target)
	}
	return nil
}

// validateRedirects 重定向：来源路径前缀 + 目标 + 状态码（301/302）。
func validateRedirects(c *RedirectsConfig) error {
	for _, rule := range c.Rules {
		from := strings.TrimSpace(rule.From)
		if !strings.HasPrefix(from, `/`) || containsStrictUnsafe(from) || strings.Contains(from, ` `) {
			return advErr(`重定向来源 %q 须为以 / 开头的路径`, from)
		}
		to := strings.TrimSpace(rule.To)
		if len(to) == 0 || containsStrictUnsafe(to) || strings.Contains(to, ` `) {
			return advErr(`重定向目标 %q 不能为空且不得含非法字符`, to)
		}
		if rule.Code != 301 && rule.Code != 302 {
			return advErr(`重定向状态码 %d 不受支持（301 / 302）`, rule.Code)
		}
	}
	return nil
}

// validateCORS CORS：来源白名单 + 凭证与通配互斥 + 方法 / 头名 token。
func validateCORS(c *CORSConfig) error {
	if !c.Enabled {
		return nil
	}
	if len(c.Origins) == 0 {
		return advErr(`CORS 允许的来源不能为空`)
	}
	wildcard := false
	for _, origin := range c.Origins {
		if origin == `*` {
			wildcard = true
			continue
		}
		if !originPattern.MatchString(origin) {
			return advErr(`CORS 来源 %q 须为完整 Origin（如 https://example.com）或 *`, origin)
		}
	}
	if c.Credentials && wildcard {
		return advErr(`CORS 允许携带凭证时，来源不能为 *（浏览器规范限制），请列出具体来源`)
	}
	for _, method := range c.Methods {
		switch method {
		case `GET`, `HEAD`, `POST`, `PUT`, `PATCH`, `DELETE`, `OPTIONS`, `*`:
		default:
			return advErr(`CORS 方法 %q 不受支持`, method)
		}
	}
	for _, list := range [][]string{c.Headers, c.ExposeHeaders} {
		for _, token := range list {
			if token != `*` && !headerTokenPattern.MatchString(token) {
				return advErr(`CORS 头名 %q 不合法`, token)
			}
		}
	}
	if c.MaxAge < 0 || c.MaxAge > 86400 {
		return advErr(`CORS 预检缓存须在 0 ~ 86400 秒之间`)
	}
	return nil
}

// validateHotlink 防盗链：允许域名 + 保护后缀。
func validateHotlink(c *HotlinkConfig) error {
	if !c.Enabled {
		return nil
	}
	if len(c.Allowed) == 0 {
		return advErr(`防盗链允许的来源域名不能为空`)
	}
	for _, domain := range c.Allowed {
		if refererDomainPattern.MatchString(domain) || net.ParseIP(domain) != nil {
			continue
		}
		return advErr(`防盗链来源 %q 须为域名（可带 *. 通配前缀）或 IP`, domain)
	}
	if len(c.Extensions) == 0 {
		return advErr(`防盗链保护的文件后缀不能为空`)
	}
	for _, ext := range c.Extensions {
		if !extPattern.MatchString(ext) {
			return advErr(`防盗链文件后缀 %q 不合法（仅字母数字，如 jpg）`, ext)
		}
	}
	return nil
}

// validateProxyTuning 代理调优：超时范围 + 请求体上限格式。
func validateProxyTuning(c *ProxyTuningConfig) error {
	if !c.Enabled {
		return nil
	}
	for _, item := range []struct {
		name  string
		value int
	}{
		{`连接超时`, c.ConnectTimeout}, {`发送超时`, c.SendTimeout}, {`读取超时`, c.ReadTimeout},
	} {
		if item.value < 0 || item.value > 3600 {
			return advErr(`代理%s须在 0 ~ 3600 秒之间（0 表示沿用引擎默认）`, item.name)
		}
	}
	if size := strings.TrimSpace(c.ClientMaxBodySize); len(size) != 0 && !bodySizePattern.MatchString(size) {
		return advErr(`请求体上限 %q 格式不合法（如 50m / 1g / 1024k）`, size)
	}
	return nil
}
