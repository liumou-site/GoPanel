// registry_perf.go 性能类能力定义：响应压缩 / 反向代理调优。
package webengine

// capGzip 响应压缩。
func capGzip() Capability {
	return Capability{
		Key: CapGzip, Label: `Gzip 压缩`, Group: GroupPerformance,
		Desc:      `对文本类响应启用 gzip 压缩，降低传输体积`,
		Engines:   allEngines,
		SiteTypes: httpSiteTypes,
		Params: []Param{
			{Key: `enabled`, Label: `启用`, Type: ParamBool, Default: false},
			{Key: `min_length`, Label: `最小压缩长度（字节）`, Type: ParamInt, Default: 1024, Min: 0, Max: 10485760,
				Hint: `Caddy 渲染为 encode minimum_length`},
			{Key: `types`, Label: `压缩的 MIME 类型`, Type: ParamText,
				Default: `text/css application/javascript application/json image/svg+xml`,
				Hint:    `空格分隔；text/html 始终压缩。Caddy 按内置类型压缩，此项仅 nginx 系生效`},
		},
	}
}

// capProxyTuning 反向代理调优（仅反代 / 子网站）。
func capProxyTuning() Capability {
	return Capability{
		Key: CapProxyTuning, Label: `代理调优`, Group: GroupPerformance,
		Desc:      `上游超时、请求体大小上限与响应缓冲（0 表示沿用引擎默认）`,
		Engines:   allEngines,
		SiteTypes: proxyTypes,
		Params: []Param{
			{Key: `enabled`, Label: `启用`, Type: ParamBool, Default: false},
			{Key: `connect_timeout`, Label: `连接超时（秒）`, Type: ParamInt, Default: 60, Min: 0, Max: 3600},
			{Key: `send_timeout`, Label: `发送超时（秒）`, Type: ParamInt, Default: 60, Min: 0, Max: 3600,
				Hint: `nginx：proxy_send_timeout；Caddy：transport write_timeout`},
			{Key: `read_timeout`, Label: `读取超时（秒）`, Type: ParamInt, Default: 60, Min: 0, Max: 3600,
				Hint: `nginx：proxy_read_timeout；Caddy：transport read_timeout`},
			{Key: `client_max_body_size`, Label: `请求体上限`, Type: ParamText, Default: `50m`,
				Hint: `如 50m / 1g（nginx：client_max_body_size；Caddy：request_body max_size）；留空沿用引擎默认`},
			{Key: `buffering`, Label: `响应缓冲`, Type: ParamBool, Default: true,
				Hint: `关闭后 nginx 为 proxy_buffering off，Caddy 为 flush_interval -1（流式响应 / SSE 场景关闭）`},
		},
	}
}
