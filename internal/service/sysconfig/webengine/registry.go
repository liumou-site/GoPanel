// registry.go 能力注册表汇总与按引擎/站点类型的能力下发。
package webengine

import (
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

// Capabilities 全量能力清单（顺序即前端展示顺序：安全 → 路由 → 性能）。
// 各能力的定义分散在 registry_security.go / registry_routing.go / registry_perf.go，
// 本函数是唯一汇总出口。
func Capabilities() []Capability {
	return []Capability{
		capHTTPSRedirect(),
		capHSTS(),
		capTLSOptions(),
		capCORS(),
		capIPACL(),
		capHotlink(),
		capRewrite(),
		capRedirects(),
		capGzip(),
		capProxyTuning(),
	}
}

// Find 按键查找能力定义。
func Find(key string) (Capability, bool) {
	for _, c := range Capabilities() {
		if c.Key == key {
			return c, true
		}
	}
	return Capability{}, false
}

// CapabilitiesResult GET /proxy/capabilities 的响应体。
type CapabilitiesResult struct {
	Engine       Engine       `json:"engine"`       // 目标引擎
	Capabilities []Capability `json:"capabilities"` // 该引擎 + 站点类型下可用的能力
}

// CapabilitiesFor 过滤出指定引擎与站点类型下可用的能力（不支持的直接不下发）。
// 站点类型非法时按反向代理处理（与建站默认类型一致）。
func CapabilitiesFor(e Engine, t proxydata.SiteType) CapabilitiesResult {
	if !t.Valid() {
		t = proxydata.SiteTypeReverse
	}
	out := make([]Capability, 0, len(Capabilities()))
	for _, c := range Capabilities() {
		if c.Supports(e, t) {
			out = append(out, c)
		}
	}
	return CapabilitiesResult{Engine: e, Capabilities: out}
}
