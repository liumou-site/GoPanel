// Package webengine 按 Web 引擎（nginx / openresty / caddy）定义网站高级功能的能力注册表。
//
// 注册表是「哪个引擎支持哪些高级能力、能力有哪些参数」的唯一事实源：
//   - 前端经 GET /proxy/capabilities 拉取能力清单，按引擎/站点类型动态渲染表单；
//   - 业务层（service/proxy）按注册表校验结构化高级配置（AdvancedConfig JSON）；
//   - 渲染层（configsync）按能力键取出参数生成对应引擎的指令。
//
// 不支持的能力直接不下发（前端隐藏），而不是下发后置灰——避免用户在
// Caddy 目标下看到只有 nginx 才有的配置项。
package webengine

import (
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

// Engine Web 引擎类型（nginx 与 openresty 配置语法一致，能力集相同）。
type Engine string

// 引擎取值
const (
	// EngineNginx nginx
	EngineNginx Engine = `nginx`
	// EngineOpenResty openresty（nginx 系）
	EngineOpenResty Engine = `openresty`
	// EngineCaddy caddy
	EngineCaddy Engine = `caddy`
)

// EngineOfKind 服务类型归一化为引擎（空/未知按历史默认 caddy）。
func EngineOfKind(kind string) Engine {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case `nginx`:
		return EngineNginx
	case `openresty`:
		return EngineOpenResty
	default:
		return EngineCaddy
	}
}

// EngineFromTargetKey 从落盘目标键（kind@native / kind@docker:<id>）解析引擎。
func EngineFromTargetKey(key string) Engine {
	kind, _, _ := strings.Cut(strings.TrimSpace(key), `@`)
	return EngineOfKind(kind)
}

// IsNginx 是否 nginx 系引擎（nginx / openresty）。
func (e Engine) IsNginx() bool { return e == EngineNginx || e == EngineOpenResty }

// 能力分组（前端按组分区展示）
const (
	// GroupSecurity 安全类（HTTPS / CORS / 访问控制 / 防盗链）
	GroupSecurity = `security`
	// GroupRouting 路由类（伪静态 / 重定向）
	GroupRouting = `routing`
	// GroupPerformance 性能类（压缩 / 代理调优）
	GroupPerformance = `performance`
)

// 能力键（AdvancedConfig JSON 的顶层键，与渲染器一一对应）
const (
	// CapGzip 响应压缩
	CapGzip = `gzip`
	// CapHTTPSRedirect HTTP 强制跳转 HTTPS（仅 nginx 系；Caddy 自动 HTTPS 原生处理）
	CapHTTPSRedirect = `https_redirect`
	// CapHSTS 严格传输安全响应头
	CapHSTS = `hsts`
	// CapTLSOptions TLS 协议版本 / 加密套件
	CapTLSOptions = `tls_options`
	// CapRewrite 伪静态（SPA 回退 / 重写规则）
	CapRewrite = `rewrite`
	// CapRedirects 路径重定向
	CapRedirects = `redirects`
	// CapCORS 跨域资源共享
	CapCORS = `cors`
	// CapIPACL IP 黑白名单
	CapIPACL = `ip_acl`
	// CapHotlink 防盗链（仅静态网站）
	CapHotlink = `hotlink`
	// CapProxyTuning 反向代理调优（超时 / 请求体上限 / 缓冲）
	CapProxyTuning = `proxy_tuning`
)

// 参数控件类型（前端按类型选择控件）
const (
	// ParamBool 开关
	ParamBool = `bool`
	// ParamInt 整数（带 Min/Max 范围）
	ParamInt = `int`
	// ParamText 单行文本
	ParamText = `text`
	// ParamTags 字符串列表（标签输入）
	ParamTags = `tags`
	// ParamEnum 单选枚举
	ParamEnum = `enum`
	// ParamRewriteRules 重写规则表（pattern / target / flag）
	ParamRewriteRules = `rewrite_rules`
	// ParamRedirectRules 重定向规则表（from / to / code / keep_uri）
	ParamRedirectRules = `redirect_rules`
)

// Option 枚举选项。
type Option struct {
	Value string `json:"value"` // 取值
	Label string `json:"label"` // 展示文案
}

// Param 能力参数定义（驱动前端控件与默认值）。
type Param struct {
	Key      string   `json:"key"`                // 参数键（AdvancedConfig 内的字段名）
	Label    string   `json:"label"`              // 展示名
	Type     string   `json:"type"`               // 控件类型（Param* 常量）
	Default  any      `json:"default,omitempty"`  // 新建时的默认值
	Min      int      `json:"min,omitempty"`      // 整数下限
	Max      int      `json:"max,omitempty"`      // 整数上限
	Options  []Option `json:"options,omitempty"`  // 枚举选项
	Hint     string   `json:"hint,omitempty"`     // 参数说明（含引擎差异提示）
	Required bool     `json:"required,omitempty"` // 启用能力后必填
}

// Capability 一项高级能力。
type Capability struct {
	Key       string               `json:"key"`        // 能力键（Cap* 常量）
	Label     string               `json:"label"`      // 展示名
	Desc      string               `json:"desc"`       // 能力说明
	Group     string               `json:"group"`      // 分组（Group* 常量）
	Engines   []Engine             `json:"engines"`    // 支持的引擎
	SiteTypes []proxydata.SiteType `json:"site_types"` // 支持的站点类型
	Params    []Param              `json:"params"`     // 参数定义
}

// Supports 判断能力在指定引擎与站点类型下是否可用。
// Caddy 子网站（sub_site）与父站点共享站点块（Caddyfile 同地址合并），
// 站点级指令会波及同域名其它路由，P0 阶段不下发任何高级能力（专家模式兜底）。
func (c Capability) Supports(e Engine, t proxydata.SiteType) bool {
	if e == EngineCaddy && t == proxydata.SiteTypeSub {
		return false
	}
	engineOK := false
	for _, item := range c.Engines {
		if item == e {
			engineOK = true
			break
		}
	}
	if !engineOK {
		return false
	}
	for _, item := range c.SiteTypes {
		if item == t {
			return true
		}
	}
	return false
}

// httpSiteTypes HTTP 类站点（高级能力不适用于四层代理）。
var httpSiteTypes = []proxydata.SiteType{
	proxydata.SiteTypeReverse, proxydata.SiteTypeStatic, proxydata.SiteTypeSub,
}

// staticOnly 仅静态网站（防盗链等依赖文件服务的 capability）。
var staticOnly = []proxydata.SiteType{proxydata.SiteTypeStatic}

// proxyTypes 反向代理 / 子网站（代理调优类能力）。
var proxyTypes = []proxydata.SiteType{proxydata.SiteTypeReverse, proxydata.SiteTypeSub}

// nginxOnly 仅 nginx 系引擎。
var nginxOnly = []Engine{EngineNginx, EngineOpenResty}

// allEngines 全部引擎。
var allEngines = []Engine{EngineNginx, EngineOpenResty, EngineCaddy}
