// store_proxy_url_test.go 代理访问地址拼装：scheme 与端口拼接规则。
package service

import (
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

func TestProxyAccessURL(t *testing.T) {
	cases := []struct {
		name string
		site *proxydata.ReverseProxy
		want string
	}{
		{`HTTP 默认端口省略`,
			&proxydata.ReverseProxy{Domain: `a.com`, ListenPort: 80, SslEnabled: `off`},
			`http://a.com`},
		{`HTTPS 默认端口省略`,
			&proxydata.ReverseProxy{Domain: `a.com`, ListenPort: 443, SslEnabled: `on`},
			`https://a.com`},
		{`HTTPS 零端口省略`,
			&proxydata.ReverseProxy{Domain: `a.com`, ListenPort: 0, SslEnabled: `on`},
			`https://a.com`},
		{`HTTPS 非默认端口拼接`,
			&proxydata.ReverseProxy{Domain: `a.com`, ListenPort: 8443, SslEnabled: `on`},
			`https://a.com:8443`},
		{`HTTP 非默认端口拼接`,
			&proxydata.ReverseProxy{Domain: `a.com`, ListenPort: 8080, SslEnabled: `off`},
			`http://a.com:8080`},
		{`多域名取首个`,
			&proxydata.ReverseProxy{Domain: `a.com, b.com`, ListenPort: 80, SslEnabled: `off`},
			`http://a.com`},
		{`空域名返回空`,
			&proxydata.ReverseProxy{Domain: ` `, ListenPort: 80, SslEnabled: `off`},
			``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := proxyAccessURL(tc.site); strings.Compare(got, tc.want) != 0 {
				t.Errorf("proxyAccessURL() = %q, want %q", got, tc.want)
			}
		})
	}
}
