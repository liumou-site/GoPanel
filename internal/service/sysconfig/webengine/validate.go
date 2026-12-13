// validate.go 结构化高级配置校验：能力适用性（引擎/站点类型）+ 参数范围 + 语义约束。
//
// 校验在落库前执行（service/proxy Create/Update），与渲染层共用同一份模型，
// 保证「表单里能填的」与「配置里能渲染的」一致；不支持的能力直接拒绝，
// 避免跨引擎提交（如 Caddy 目标带 https_redirect）写出无法加载的配置。
package webengine

import (
	"fmt"
	"net"
	"regexp"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

// Validate 校验高级配置在指定引擎 / 站点类型 / SSL 状态下是否合法。
// adv 为 nil 或空配置恒合法（存量站点未配置高级能力）。
func Validate(adv *Advanced, e Engine, t proxydata.SiteType, sslEnabled bool) error {
	if adv == nil {
		return nil
	}
	presence := []struct {
		key     string
		present bool
		check   func() error
	}{
		{CapGzip, adv.Gzip != nil, func() error { return validateGzip(adv.Gzip) }},
		{CapHTTPSRedirect, adv.HTTPSRedirect != nil, func() error {
			if adv.HTTPSRedirect.Enabled && !sslEnabled {
				return advErr(`HTTPS 强制跳转需要先启用 SSL`)
			}
			return nil
		}},
		{CapHSTS, adv.HSTS != nil, func() error { return validateHSTS(adv.HSTS, sslEnabled) }},
		{CapTLSOptions, adv.TLSOptions != nil, func() error { return validateTLSOptions(adv.TLSOptions, e, sslEnabled) }},
		{CapRewrite, adv.Rewrite != nil, func() error { return validateRewrite(adv.Rewrite, e, t) }},
		{CapRedirects, adv.Redirects != nil, func() error { return validateRedirects(adv.Redirects) }},
		{CapCORS, adv.CORS != nil, func() error { return validateCORS(adv.CORS) }},
		{CapIPACL, adv.IPACL != nil, func() error { return validateIPACL(adv.IPACL) }},
		{CapHotlink, adv.Hotlink != nil, func() error { return validateHotlink(adv.Hotlink) }},
		{CapProxyTuning, adv.ProxyTuning != nil, func() error { return validateProxyTuning(adv.ProxyTuning) }},
	}
	for _, item := range presence {
		if !item.present {
			continue
		}
		cap, ok := Find(item.key)
		if !ok || !cap.Supports(e, t) {
			return advErr(`当前部署引擎（%s）或站点类型（%s）不支持「%s」能力，请移除对应配置`, e, t, item.key)
		}
		if err := item.check(); err != nil {
			return err
		}
	}
	return nil
}

// advErr 统一的高级配置业务错误。
func advErr(format string, args ...any) error {
	return berrors.New(berrors.CodeSiteAdvancedInvalid, fmt.Sprintf(format, args...))
}

// 校验用正则与字符集（与 service/proxy 的站点字段校验同口径，
// 但按参数语义细分：正则 pattern 允许 {} 量词，MIME / 头名各有白名单）。
var (
	// strictUnsafeChars 配置语法符号与控制字符（绝大多数参数值拒绝）。
	strictUnsafeChars = []string{"\r", "\n", "\t", "\x00", ";", "{", "}", `"`, "'", "#", "`"}
	// mimePattern MIME 类型 token（type/subtype，允许 + . - 等注册符号）。
	mimePattern = regexp.MustCompile(`^[A-Za-z0-9!#$&^_.+-]+/[A-Za-z0-9!#$&^_.+-]+$`)
	// originPattern 完整 Origin（scheme://host[:port]，不允许通配子域——map 精确匹配无法表达）。
	originPattern = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)
	// headerTokenPattern HTTP 头名 token。
	headerTokenPattern = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	// extPattern 文件后缀 token。
	extPattern = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	// refererDomainPattern 防盗链允许域名（允许 *. 通配前缀）。
	refererDomainPattern = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	// bodySizePattern 请求体上限（nginx 风格 50m / 1g / 1024k / 纯字节）。
	bodySizePattern = regexp.MustCompile(`^[0-9]+[kKmMgG]?$`)
)

// containsStrictUnsafe 是否含配置语法符号 / 控制字符。
func containsStrictUnsafe(v string) bool {
	for _, bad := range strictUnsafeChars {
		if strings.Contains(v, bad) {
			return true
		}
	}
	return false
}

// validateGzip 压缩参数：长度范围 + MIME 列表。
func validateGzip(c *GzipConfig) error {
	if !c.Enabled {
		return nil
	}
	if c.MinLength < 0 || c.MinLength > 10485760 {
		return advErr(`Gzip 最小压缩长度须在 0 ~ 10485760 字节之间`)
	}
	for _, token := range strings.Fields(c.Types) {
		if token == `*/*` {
			continue
		}
		if !mimePattern.MatchString(token) {
			return advErr(`Gzip 压缩类型 %q 不是合法的 MIME 类型`, token)
		}
	}
	return nil
}

// validateHSTS HSTS 参数：有效期范围 + 依赖 SSL。
func validateHSTS(c *HSTSConfig, sslEnabled bool) error {
	if !c.Enabled {
		return nil
	}
	if !sslEnabled {
		return advErr(`HSTS 需要先启用 SSL（明文 HTTP 下发送 HSTS 头无意义且会被浏览器忽略）`)
	}
	if c.MaxAge < 0 || c.MaxAge > 315360000 {
		return advErr(`HSTS 有效期须在 0 ~ 315360000 秒之间`)
	}
	return nil
}

// validateTLSOptions TLS 参数：协议白名单 + 套件仅 nginx 系 + 依赖 SSL。
func validateTLSOptions(c *TLSOptionsConfig, e Engine, sslEnabled bool) error {
	if !c.Enabled {
		return nil
	}
	if !sslEnabled {
		return advErr(`TLS 选项需要先启用 SSL`)
	}
	if len(c.Protocols) == 0 {
		return advErr(`TLS 选项启用后至少选择一个协议版本`)
	}
	for _, p := range c.Protocols {
		if p != `TLSv1.2` && p != `TLSv1.3` {
			return advErr(`TLS 协议版本 %q 不受支持（仅 TLSv1.2 / TLSv1.3）`, p)
		}
	}
	if strings.TrimSpace(c.Ciphers) != `` {
		if !e.IsNginx() {
			return advErr(`Caddy 自动管理加密套件，不支持自定义 ssl_ciphers，请清空加密套件`)
		}
		if containsStrictUnsafe(c.Ciphers) {
			return advErr(`加密套件包含非法字符`)
		}
	}
	return nil
}

// validateIPACL IP 名单：模式枚举 + 每项须为合法 IP / CIDR。
func validateIPACL(c *IPACLConfig) error {
	if c.Mode != `allow` && c.Mode != `deny` {
		return advErr(`IP 访问控制模式须为 allow（白名单）或 deny（黑名单）`)
	}
	if len(c.List) == 0 {
		return advErr(`IP 访问控制列表不能为空`)
	}
	for _, item := range c.List {
		item = strings.TrimSpace(item)
		if net.ParseIP(item) != nil {
			continue
		}
		if _, _, err := net.ParseCIDR(item); err != nil {
			return advErr(`IP 列表项 %q 不是合法的 IP 地址或 CIDR 网段`, item)
		}
	}
	return nil
}
