// advanced.go 结构化高级配置（ReverseProxy.AdvancedConfig JSON）的模型与解析。
//
// 顶层键 = 能力键（Cap* 常量），值 = 该能力的参数对象；能力缺席（null/缺省）
// 表示未配置，渲染时完全跳过——存量站点（AdvancedConfig 为空）行为不变。
// 自由文本 expert 片段仍走 ExtraConfig，两者互不替代。
package webengine

import (
	"encoding/json"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// Advanced 站点结构化高级配置。
type Advanced struct {
	Gzip          *GzipConfig        `json:"gzip,omitempty"`
	HTTPSRedirect *ToggleConfig      `json:"https_redirect,omitempty"`
	HSTS          *HSTSConfig        `json:"hsts,omitempty"`
	TLSOptions    *TLSOptionsConfig  `json:"tls_options,omitempty"`
	Rewrite       *RewriteConfig     `json:"rewrite,omitempty"`
	Redirects     *RedirectsConfig   `json:"redirects,omitempty"`
	CORS          *CORSConfig        `json:"cors,omitempty"`
	IPACL         *IPACLConfig       `json:"ip_acl,omitempty"`
	Hotlink       *HotlinkConfig     `json:"hotlink,omitempty"`
	ProxyTuning   *ProxyTuningConfig `json:"proxy_tuning,omitempty"`
}

// ToggleConfig 仅含开关的能力（https_redirect）。
type ToggleConfig struct {
	Enabled bool `json:"enabled"`
}

// GzipConfig 响应压缩参数。
type GzipConfig struct {
	Enabled   bool   `json:"enabled"`
	MinLength int    `json:"min_length"`
	Types     string `json:"types"`
}

// HSTSConfig 严格传输安全参数。
type HSTSConfig struct {
	Enabled           bool `json:"enabled"`
	MaxAge            int  `json:"max_age"`
	IncludeSubdomains bool `json:"include_subdomains"`
	Preload           bool `json:"preload"`
}

// TLSOptionsConfig TLS 协议 / 套件参数。
type TLSOptionsConfig struct {
	Enabled   bool     `json:"enabled"`
	Protocols []string `json:"protocols"`
	Ciphers   string   `json:"ciphers"`
}

// RewriteRule 一条重写规则（nginx 正则 rewrite；Caddy 精确路径内部重写）。
type RewriteRule struct {
	Pattern string `json:"pattern"`
	Target  string `json:"target"`
	Flag    string `json:"flag"`
}

// RewriteConfig 伪静态参数。
type RewriteConfig struct {
	SPA   bool          `json:"spa"`
	Rules []RewriteRule `json:"rules"`
}

// RedirectRule 一条重定向规则。KeepURI 为真时把原始请求 URI（路径+查询串）
// 追加到目标地址后（两引擎同口径，适合整站 / 换域名跳转）。
type RedirectRule struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Code    int    `json:"code"`
	KeepURI bool   `json:"keep_uri"`
}

// RedirectsConfig 重定向参数。
type RedirectsConfig struct {
	Rules []RedirectRule `json:"rules"`
}

// CORSConfig 跨域参数。
type CORSConfig struct {
	Enabled       bool     `json:"enabled"`
	Origins       []string `json:"origins"`
	Methods       []string `json:"methods"`
	Headers       []string `json:"headers"`
	ExposeHeaders []string `json:"expose_headers"`
	Credentials   bool     `json:"credentials"`
	MaxAge        int      `json:"max_age"`
}

// IPACLConfig IP 名单参数（mode：allow 白名单 / deny 黑名单）。
type IPACLConfig struct {
	Mode string   `json:"mode"`
	List []string `json:"list"`
}

// HotlinkConfig 防盗链参数。
type HotlinkConfig struct {
	Enabled    bool     `json:"enabled"`
	Allowed    []string `json:"allowed"`
	AllowEmpty bool     `json:"allow_empty"`
	Extensions []string `json:"extensions"`
}

// ProxyTuningConfig 代理调优参数。Buffering 用指针区分「未填」（默认开）与显式关闭。
type ProxyTuningConfig struct {
	Enabled           bool   `json:"enabled"`
	ConnectTimeout    int    `json:"connect_timeout"`
	SendTimeout       int    `json:"send_timeout"`
	ReadTimeout       int    `json:"read_timeout"`
	ClientMaxBodySize string `json:"client_max_body_size"`
	Buffering         *bool  `json:"buffering,omitempty"`
}

// IsBuffering 响应缓冲开关（未填默认开启，与引擎默认行为一致）。
func (c *ProxyTuningConfig) IsBuffering() bool {
	return c == nil || c.Buffering == nil || *c.Buffering
}

// Parse 解析 AdvancedConfig JSON（空串返回空配置；未知键 / 非法 JSON 拒绝）。
func Parse(raw string) (*Advanced, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) == 0 {
		return &Advanced{}, nil
	}
	adv := &Advanced{}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(adv); err != nil {
		return nil, berrors.Wrap(berrors.CodeSiteAdvancedInvalid,
			`高级配置不是合法的 JSON 或包含未知字段：`+err.Error(), err)
	}
	if dec.More() {
		return nil, berrors.New(berrors.CodeSiteAdvancedInvalid, `高级配置 JSON 后存在多余内容`)
	}
	return adv, nil
}

// Suffix 生成站点级唯一后缀（nginx map 变量名 / Caddy 命名匹配器名用）：
// 优先取 UUID 前 8 位（hex，天然合法）；预览态无 UUID 时回退站点名清洗值。
func Suffix(uuid, name string) string {
	if len(uuid) >= 8 {
		return sanitizeIdent(uuid[:8])
	}
	s := sanitizeIdent(name)
	if len(s) == 0 {
		return `site`
	}
	return s
}

// sanitizeIdent 清洗为标识符字符（字母 / 数字 / 下划线）。
func sanitizeIdent(v string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			return r
		default:
			return '_'
		}
	}, strings.TrimSpace(v))
}

// Active 判断各能力是否生效（缺席 / 未启用 / 空规则 = 不渲染）。

// GzipActive 压缩是否生效。
func (a *Advanced) GzipActive() bool { return a != nil && a.Gzip != nil && a.Gzip.Enabled }

// HTTPSRedirectActive 是否强制 HTTPS 跳转。
func (a *Advanced) HTTPSRedirectActive() bool {
	return a != nil && a.HTTPSRedirect != nil && a.HTTPSRedirect.Enabled
}

// HSTSActive HSTS 是否生效。
func (a *Advanced) HSTSActive() bool { return a != nil && a.HSTS != nil && a.HSTS.Enabled }

// TLSOptionsActive TLS 选项是否生效。
func (a *Advanced) TLSOptionsActive() bool {
	return a != nil && a.TLSOptions != nil && a.TLSOptions.Enabled
}

// RewriteActive 伪静态是否生效（SPA 或任一规则）。
func (a *Advanced) RewriteActive() bool {
	return a != nil && a.Rewrite != nil && (a.Rewrite.SPA || len(a.Rewrite.Rules) > 0)
}

// RedirectsActive 重定向是否生效。
func (a *Advanced) RedirectsActive() bool {
	return a != nil && a.Redirects != nil && len(a.Redirects.Rules) > 0
}

// CORSActive CORS 是否生效。
func (a *Advanced) CORSActive() bool { return a != nil && a.CORS != nil && a.CORS.Enabled }

// IPACLActive IP 名单是否生效。
func (a *Advanced) IPACLActive() bool {
	return a != nil && a.IPACL != nil && len(a.IPACL.List) > 0
}

// HotlinkActive 防盗链是否生效。
func (a *Advanced) HotlinkActive() bool {
	return a != nil && a.Hotlink != nil && a.Hotlink.Enabled && len(a.Hotlink.Allowed) > 0
}

// ProxyTuningActive 代理调优是否生效。
func (a *Advanced) ProxyTuningActive() bool {
	return a != nil && a.ProxyTuning != nil && a.ProxyTuning.Enabled
}
