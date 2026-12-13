// registry_security.go 安全类能力定义：HTTPS 跳转 / HSTS / TLS 选项 / CORS / IP 名单 / 防盗链。
package webengine

// capHTTPSRedirect HTTP 强制跳转 HTTPS。
// 仅 nginx 系：Caddy 自动 HTTPS 原生完成 HTTP→HTTPS 跳转，无需（也无法按站点）配置。
func capHTTPSRedirect() Capability {
	return Capability{
		Key: CapHTTPSRedirect, Label: `HTTPS 强制跳转`, Group: GroupSecurity,
		Desc:      `启用后追加 80 端口监听，把 HTTP 请求 301 跳转到 HTTPS（需先启用 SSL）`,
		Engines:   nginxOnly,
		SiteTypes: httpSiteTypes,
		Params: []Param{
			{Key: `enabled`, Label: `启用`, Type: ParamBool, Default: false},
		},
	}
}

// capHSTS 严格传输安全（Strict-Transport-Security）响应头。
func capHSTS() Capability {
	return Capability{
		Key: CapHSTS, Label: `HSTS`, Group: GroupSecurity,
		Desc:      `告知浏览器在有效期内只通过 HTTPS 访问本站（需先启用 SSL）`,
		Engines:   allEngines,
		SiteTypes: httpSiteTypes,
		Params: []Param{
			{Key: `enabled`, Label: `启用`, Type: ParamBool, Default: false},
			{Key: `max_age`, Label: `有效期（秒）`, Type: ParamInt, Default: 31536000, Min: 0, Max: 315360000},
			{Key: `include_subdomains`, Label: `包含子域名`, Type: ParamBool, Default: false},
			{Key: `preload`, Label: `预加载（preload）`, Type: ParamBool, Default: false,
				Hint: `加入浏览器 HSTS 预加载列表需另行提交申请，开启前请确认全站 HTTPS 就绪`},
		},
	}
}

// capTLSOptions TLS 协议版本与加密套件。
func capTLSOptions() Capability {
	return Capability{
		Key: CapTLSOptions, Label: `TLS 选项`, Group: GroupSecurity,
		Desc:      `限制 TLS 协议版本与加密套件（需先启用 SSL）`,
		Engines:   allEngines,
		SiteTypes: httpSiteTypes,
		Params: []Param{
			{Key: `enabled`, Label: `启用`, Type: ParamBool, Default: false},
			{Key: `protocols`, Label: `协议版本`, Type: ParamTags, Required: true,
				Default: []string{`TLSv1.2`, `TLSv1.3`},
				Options: []Option{{Value: `TLSv1.2`, Label: `TLSv1.2`}, {Value: `TLSv1.3`, Label: `TLSv1.3`}},
				Hint:    `Caddy 渲染为 tls protocols 子块；建议仅保留 TLSv1.2 / TLSv1.3`},
			{Key: `ciphers`, Label: `加密套件`, Type: ParamText,
				Hint: `仅 nginx 系支持（ssl_ciphers，OpenSSL 套件语法）；Caddy 自动管理套件，填写将被拒绝`},
		},
	}
}

// capCORS 跨域资源共享。
func capCORS() Capability {
	return Capability{
		Key: CapCORS, Label: `跨域访问（CORS）`, Group: GroupSecurity,
		Desc:      `为响应追加 Access-Control-Allow-* 头并应答 OPTIONS 预检请求`,
		Engines:   allEngines,
		SiteTypes: httpSiteTypes,
		Params: []Param{
			{Key: `enabled`, Label: `启用`, Type: ParamBool, Default: false},
			{Key: `origins`, Label: `允许的来源`, Type: ParamTags, Required: true,
				Default: []string{}, Hint: `完整 Origin（如 https://example.com）或 *；多来源按请求 Origin 精确匹配回写；携带凭证时不允许 *`},
			{Key: `methods`, Label: `允许的方法`, Type: ParamTags,
				Default: []string{`GET`, `POST`, `OPTIONS`},
				Options: []Option{{Value: `GET`}, {Value: `HEAD`}, {Value: `POST`}, {Value: `PUT`}, {Value: `PATCH`}, {Value: `DELETE`}, {Value: `OPTIONS`}, {Value: `*`}}},
			{Key: `headers`, Label: `允许的请求头`, Type: ParamTags, Default: []string{`*`}},
			{Key: `expose_headers`, Label: `暴露的响应头`, Type: ParamTags, Default: []string{}},
			{Key: `credentials`, Label: `允许携带凭证`, Type: ParamBool, Default: false,
				Hint: `开启后允许来源不能为 *（浏览器规范限制）`},
			{Key: `max_age`, Label: `预检缓存（秒）`, Type: ParamInt, Default: 600, Min: 0, Max: 86400},
		},
	}
}

// capIPACL IP 黑白名单。
func capIPACL() Capability {
	return Capability{
		Key: CapIPACL, Label: `IP 访问控制`, Group: GroupSecurity,
		Desc:      `按客户端 IP / 网段放行或拦截（黑名单：拒绝列表内地址；白名单：仅放行列表内地址）`,
		Engines:   allEngines,
		SiteTypes: httpSiteTypes,
		Params: []Param{
			{Key: `mode`, Label: `模式`, Type: ParamEnum, Default: `deny`, Required: true,
				Options: []Option{{Value: `deny`, Label: `黑名单（拒绝以下地址）`}, {Value: `allow`, Label: `白名单（仅允许以下地址）`}}},
			{Key: `list`, Label: `IP / 网段列表`, Type: ParamTags, Required: true,
				Default: []string{}, Hint: `如 1.2.3.4 或 10.0.0.0/8，须为合法 IP 或 CIDR`},
		},
	}
}

// capHotlink 防盗链（仅静态网站：反代站点的资源由上游服务负责校验）。
func capHotlink() Capability {
	return Capability{
		Key: CapHotlink, Label: `防盗链`, Group: GroupSecurity,
		Desc:      `校验 Referer，拦截非允许来源对静态资源的直接引用`,
		Engines:   allEngines,
		SiteTypes: staticOnly,
		Params: []Param{
			{Key: `enabled`, Label: `启用`, Type: ParamBool, Default: false},
			{Key: `allowed`, Label: `允许的来源域名`, Type: ParamTags, Required: true,
				Default: []string{}, Hint: `如 example.com 或 *.example.com；本站域名自动放行（nginx 系）`},
			{Key: `allow_empty`, Label: `允许空 Referer`, Type: ParamBool, Default: true,
				Hint: `浏览器直接访问 / 部分客户端不带 Referer，关闭后这类请求也会被拦截`},
			{Key: `extensions`, Label: `保护的文件后缀`, Type: ParamTags, Required: true,
				Default: []string{`jpg`, `jpeg`, `png`, `gif`, `webp`}},
		},
	}
}
