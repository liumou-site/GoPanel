// advanced_test.go 站点 SSL 证书必填口径的单测。
//
// 站点表单已移除“协议”独立选项，SSL 开关是唯一入口；启用 SSL 后必须选择
// 证书，Caddy 可用自动签发（ACME）代替。本用例锁定后端与前端同一口径。
package proxy

import (
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

func TestCheckSslCertRequired(t *testing.T) {
	cases := []struct {
		name     string
		site     *proxydata.ReverseProxy
		target   string
		wantCode berrors.ErrorCode
		wantWord string
	}{
		{
			name:     "nginx 启用 SSL 未选证书",
			site:     &proxydata.ReverseProxy{Type: proxydata.SiteTypeReverse, SslEnabled: `on`},
			target:   `nginx@native`,
			wantCode: berrors.CodeSiteSslCertRequired,
			wantWord: `选择面板托管证书`,
		},
		{
			name:     "openresty 历史 protocol=https 未选证书",
			site:     &proxydata.ReverseProxy{Type: proxydata.SiteTypeReverse, Protocol: proxydata.SiteProtocolHTTPS},
			target:   `openresty@docker:openresty`,
			wantCode: berrors.CodeSiteSslCertRequired,
			wantWord: `选择面板托管证书`,
		},
		{
			name:     "caddy 启用 SSL 未选证书且未自动签发",
			site:     &proxydata.ReverseProxy{Type: proxydata.SiteTypeReverse, SslEnabled: `on`, SslAuto: `off`},
			target:   `caddy@native`,
			wantCode: berrors.CodeSiteSslCertRequired,
			wantWord: `自动签发`,
		},
		{
			name:     "caddy 自动签发代替证书",
			site:     &proxydata.ReverseProxy{Type: proxydata.SiteTypeReverse, SslEnabled: `on`, SslAuto: `on`, Domain: `example.com`},
			target:   `caddy@native`,
			wantCode: ``,
		},
		{
			name:     "nginx 引用证书",
			site:     &proxydata.ReverseProxy{Type: proxydata.SiteTypeReverse, SslEnabled: `on`, SslCertUuid: `cert-uuid`},
			target:   `nginx@native`,
			wantCode: ``,
		},
		{
			name:     "TCP 代理不校验证书",
			site:     &proxydata.ReverseProxy{Type: proxydata.SiteTypeTCP, SslEnabled: `on`},
			target:   `nginx@native`,
			wantCode: ``,
		},
		{
			name:     "关闭 SSL 不校验证书",
			site:     &proxydata.ReverseProxy{Type: proxydata.SiteTypeReverse, SslEnabled: `off`},
			target:   `nginx@native`,
			wantCode: ``,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSslCertRequired(tc.site, tc.target)
			if strings.Compare(string(tc.wantCode), ``) == 0 {
				if err != nil {
					t.Fatalf(`不应被拦截: %v`, err)
				}
				return
			}
			if err == nil {
				t.Fatalf(`应返回错误码 %q`, tc.wantCode)
			}
			if got := berrors.CodeOf(err); got != tc.wantCode {
				t.Fatalf(`错误码 = %q，期望 %q`, got, tc.wantCode)
			}
			if !strings.Contains(err.Error(), tc.wantWord) {
				t.Fatalf(`文案缺少 %q: %s`, tc.wantWord, err.Error())
			}
		})
	}
}
