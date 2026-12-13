package proxy

import (
	"errors"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// TestValidateSiteRejectsConfigInjection 站点字段会直接渲染进 nginx 配置，
// 换行 / 分号等注入字符必须在业务入口被拒绝，而不是等到写盘后才发现。
func TestValidateSiteRejectsConfigInjection(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*proxydata.ReverseProxy)
		ok     bool
	}{
		{name: `正常域名`, mutate: func(m *proxydata.ReverseProxy) { m.Domain = `a.example.com, b.example.com` }, ok: true},
		{name: `通配域名`, mutate: func(m *proxydata.ReverseProxy) { m.Domain = `*.example.com` }, ok: true},
		{name: `空域名`, mutate: func(m *proxydata.ReverseProxy) { m.Domain = `` }, ok: true},
		{name: `域名带换行注入`, mutate: func(m *proxydata.ReverseProxy) {
			m.Domain = "a.com\n\troot /;"
		}, ok: false},
		{name: `域名带分号`, mutate: func(m *proxydata.ReverseProxy) { m.Domain = `a.com;}` }, ok: false},
		{name: `路径带换行`, mutate: func(m *proxydata.ReverseProxy) { m.Path = "/api\nreturn 200;" }, ok: false},
		{name: `静态目录带分号`, mutate: func(m *proxydata.ReverseProxy) {
			m.Type = proxydata.SiteTypeStatic
			m.SiteDir = "/www;}"
		}, ok: false},
		{name: `名称带换行`, mutate: func(m *proxydata.ReverseProxy) { m.Name = "site\n}" }, ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &proxydata.ReverseProxy{Name: `site`, Type: proxydata.SiteTypeReverse, Domain: `a.example.com`}
			tc.mutate(m)
			err := validateSite(m)
			if tc.ok && err != nil {
				t.Fatalf(`应放行，实际报错: %v`, err)
			}
			if !tc.ok {
				if err == nil {
					t.Fatalf(`应拒绝，实际放行`)
				}
				if !errors.Is(err, berrors.ErrInvalidInput) {
					t.Fatalf(`拒绝原因应为参数非法，实际: %v`, err)
				}
			}
		})
	}
}

// TestUpstreamRequiredBySiteType 锁定职责边界：只有反向代理/子网站需要上游。
func TestUpstreamRequiredBySiteType(t *testing.T) {
	cases := []struct {
		typ  proxydata.SiteType
		want bool
	}{
		{proxydata.SiteTypeReverse, true},
		{proxydata.SiteTypeSub, true},
		{proxydata.SiteTypeStatic, false},
		{proxydata.SiteTypeTCP, false},
	}
	for _, tc := range cases {
		if got := upstreamRequired(tc.typ); got != tc.want {
			t.Fatalf(`类型 %s 是否需要上游 = %v，期望 %v`, tc.typ, got, tc.want)
		}
	}
}
