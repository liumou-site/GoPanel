// registry_routing.go 路由类能力定义：伪静态 / 重定向。
package webengine

// capRewrite 伪静态（SPA 回退 + 重写规则）。
func capRewrite() Capability {
	return Capability{
		Key: CapRewrite, Label: `伪静态 / 重写`, Group: GroupRouting,
		Desc:      `SPA 单页应用回退（仅静态网站）与 URL 重写规则`,
		Engines:   allEngines,
		SiteTypes: httpSiteTypes,
		Params: []Param{
			{Key: `spa`, Label: `SPA 回退`, Type: ParamBool, Default: false,
				Hint: `仅静态网站：找不到文件时回退到 /index.html（try_files）`},
			{Key: `rules`, Label: `重写规则`, Type: ParamRewriteRules, Default: []any{},
				Hint: `nginx 系为正则 rewrite（flag：last/break/redirect/permanent）；Caddy 仅支持精确路径的内部重写（pattern 须为普通路径，flag 留空）`},
		},
	}
}

// capRedirects 路径重定向。
func capRedirects() Capability {
	return Capability{
		Key: CapRedirects, Label: `重定向`, Group: GroupRouting,
		Desc:      `把匹配路径的请求重定向到目标地址（301 永久 / 302 临时）`,
		Engines:   allEngines,
		SiteTypes: httpSiteTypes,
		Params: []Param{
			{Key: `rules`, Label: `重定向规则`, Type: ParamRedirectRules, Default: []any{},
				Hint: `来源为路径前缀（/ 表示整站）；保留原始 URI 时把原请求路径与查询串追加到目标后（适合整站 / 换域名跳转），目标地址请勿以 / 结尾`},
		},
	}
}
