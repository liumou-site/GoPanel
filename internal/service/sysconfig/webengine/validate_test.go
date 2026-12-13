// validate_test.go 能力注册表 / 高级配置解析与校验的 table-driven 单测。
package webengine

import (
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

// mustParse 解析合法 JSON（失败即终止用例）。
func mustParse(t *testing.T, raw string) *Advanced {
	t.Helper()
	adv, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse(%q) 失败: %v", raw, err)
	}
	return adv
}

func TestParseAdvanced(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"空串", ``, false},
		{"空白", "  \n", false},
		{"null", `null`, false},
		{"合法gzip", `{"gzip":{"enabled":true,"min_length":1024,"types":"text/css"}}`, false},
		{"未知能力键", `{"rate_limit":{"enabled":true}}`, true},
		{"未知参数字段", `{"gzip":{"enabled":true,"level":5}}`, true},
		{"非法JSON", `{"gzip":`, true},
		{"尾随内容", `{"gzip":{"enabled":true}} {}`, true},
		{"类型错误", `{"gzip":{"enabled":"yes"}}`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(c.raw)
			if (err != nil) != c.wantErr {
				t.Fatalf("Parse(%q) err=%v, wantErr=%v", c.raw, err, c.wantErr)
			}
		})
	}
}

func TestValidateApplicability(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		engine  Engine
		site    proxydata.SiteType
		ssl     bool
		wantErr string // 期望错误包含的关键词（空=期望通过）
	}{
		{"caddy无https跳转", `{"https_redirect":{"enabled":true}}`, EngineCaddy, proxydata.SiteTypeReverse, true, `不支持`},
		{"四层无高级能力", `{"gzip":{"enabled":true}}`, EngineNginx, proxydata.SiteTypeTCP, false, `不支持`},
		{"反代无防盗链", `{"hotlink":{"enabled":true,"allowed":["a.com"],"extensions":["jpg"]}}`, EngineNginx, proxydata.SiteTypeReverse, false, `不支持`},
		{"静态无代理调优", `{"proxy_tuning":{"enabled":true}}`, EngineNginx, proxydata.SiteTypeStatic, false, `不支持`},
		{"caddy子网站全拒", `{"gzip":{"enabled":true}}`, EngineCaddy, proxydata.SiteTypeSub, false, `不支持`},
		{"nginx反代gzip", `{"gzip":{"enabled":true}}`, EngineNginx, proxydata.SiteTypeReverse, false, ``},
		{"openresty同nginx", `{"https_redirect":{"enabled":true}}`, EngineOpenResty, proxydata.SiteTypeReverse, true, ``},
		{"SPA仅静态", `{"rewrite":{"spa":true}}`, EngineNginx, proxydata.SiteTypeReverse, false, `静态网站`},
		{"SPA静态合法", `{"rewrite":{"spa":true}}`, EngineCaddy, proxydata.SiteTypeStatic, false, ``},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Validate(mustParse(t, c.raw), c.engine, c.site, c.ssl)
			if c.wantErr == `` {
				if err != nil {
					t.Fatalf("期望通过，实际 %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("期望错误含 %q，实际 %v", c.wantErr, err)
			}
		})
	}
}

func TestValidateSemantics(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		engine  Engine
		site    proxydata.SiteType
		ssl     bool
		wantErr string
	}{
		{"HSTS无SSL", `{"hsts":{"enabled":true,"max_age":31536000}}`, EngineNginx, proxydata.SiteTypeReverse, false, `SSL`},
		{"HSTS有SSL", `{"hsts":{"enabled":true,"max_age":31536000}}`, EngineNginx, proxydata.SiteTypeReverse, true, ``},
		{"HSTS越界", `{"hsts":{"enabled":true,"max_age":999999999}}`, EngineCaddy, proxydata.SiteTypeReverse, true, `有效期`},
		{"跳转无SSL", `{"https_redirect":{"enabled":true}}`, EngineNginx, proxydata.SiteTypeReverse, false, `SSL`},
		{"caddy套件拒绝", `{"tls_options":{"enabled":true,"protocols":["TLSv1.2"],"ciphers":"HIGH"}}`, EngineCaddy, proxydata.SiteTypeReverse, true, `Caddy`},
		{"nginx套件合法", `{"tls_options":{"enabled":true,"protocols":["TLSv1.2","TLSv1.3"],"ciphers":"HIGH:!aNULL"}}`, EngineNginx, proxydata.SiteTypeReverse, true, ``},
		{"协议白名单", `{"tls_options":{"enabled":true,"protocols":["TLSv1"]}}`, EngineNginx, proxydata.SiteTypeReverse, true, `协议版本`},
		{"协议为空", `{"tls_options":{"enabled":true,"protocols":[]}}`, EngineNginx, proxydata.SiteTypeReverse, true, `至少`},
		{"CORS凭证通配互斥", `{"cors":{"enabled":true,"origins":["*"],"credentials":true}}`, EngineNginx, proxydata.SiteTypeReverse, false, `凭证`},
		{"CORS凭证具体来源", `{"cors":{"enabled":true,"origins":["https://a.com"],"credentials":true}}`, EngineCaddy, proxydata.SiteTypeReverse, false, ``},
		{"CORS非法来源", `{"cors":{"enabled":true,"origins":["a.com"]}}`, EngineNginx, proxydata.SiteTypeReverse, false, `Origin`},
		{"CORS空来源", `{"cors":{"enabled":true,"origins":[]}}`, EngineNginx, proxydata.SiteTypeReverse, false, `不能为空`},
		{"IP名单合法", `{"ip_acl":{"mode":"deny","list":["1.2.3.4","10.0.0.0/8"]}}`, EngineNginx, proxydata.SiteTypeReverse, false, ``},
		{"IP名单非法项", `{"ip_acl":{"mode":"deny","list":["999.1.1.1"]}}`, EngineCaddy, proxydata.SiteTypeReverse, false, `CIDR`},
		{"IP名单模式", `{"ip_acl":{"mode":"block","list":["1.2.3.4"]}}`, EngineNginx, proxydata.SiteTypeReverse, false, `模式`},
		{"重定向307拒绝", `{"redirects":{"rules":[{"from":"/a","to":"/b","code":307}]}}`, EngineNginx, proxydata.SiteTypeReverse, false, `状态码`},
		{"重定向合法", `{"redirects":{"rules":[{"from":"/a","to":"https://b.com","code":301,"keep_uri":true}]}}`, EngineCaddy, proxydata.SiteTypeReverse, false, ``},
		{"重定向来源非法", `{"redirects":{"rules":[{"from":"a","to":"/b","code":301}]}}`, EngineNginx, proxydata.SiteTypeReverse, false, `路径`},
		{"caddy正则重写拒绝", `{"rewrite":{"rules":[{"pattern":"^/a(.*)$","target":"/b$1"}]}}`, EngineCaddy, proxydata.SiteTypeReverse, false, `精确路径`},
		{"caddy路径重写合法", `{"rewrite":{"rules":[{"pattern":"/old.html","target":"/new.html"}]}}`, EngineCaddy, proxydata.SiteTypeReverse, false, ``},
		{"nginx正则重写合法", `{"rewrite":{"rules":[{"pattern":"^/a(.*)$","target":"/b$1","flag":"permanent"}]}}`, EngineNginx, proxydata.SiteTypeReverse, false, ``},
		{"nginx标志非法", `{"rewrite":{"rules":[{"pattern":"^/a$","target":"/b","flag":"gone"}]}}`, EngineNginx, proxydata.SiteTypeReverse, false, `标志`},
		{"防盗链空来源", `{"hotlink":{"enabled":true,"allowed":[],"extensions":["jpg"]}}`, EngineNginx, proxydata.SiteTypeStatic, false, `不能为空`},
		{"防盗链非法后缀", `{"hotlink":{"enabled":true,"allowed":["a.com"],"extensions":["j pg"]}}`, EngineNginx, proxydata.SiteTypeStatic, false, `后缀`},
		{"防盗链合法", `{"hotlink":{"enabled":true,"allowed":["*.a.com"],"extensions":["jpg","png"]}}`, EngineCaddy, proxydata.SiteTypeStatic, false, ``},
		{"调优越界", `{"proxy_tuning":{"enabled":true,"read_timeout":4000}}`, EngineNginx, proxydata.SiteTypeReverse, false, `读取超时`},
		{"调优体积格式", `{"proxy_tuning":{"enabled":true,"client_max_body_size":"50x"}}`, EngineCaddy, proxydata.SiteTypeReverse, false, `请求体上限`},
		{"调优合法", `{"proxy_tuning":{"enabled":true,"connect_timeout":30,"client_max_body_size":"1g","buffering":false}}`, EngineCaddy, proxydata.SiteTypeReverse, false, ``},
		{"gzip非法MIME", `{"gzip":{"enabled":true,"types":"textcss"}}`, EngineNginx, proxydata.SiteTypeReverse, false, `MIME`},
		{"gzip通配合法", `{"gzip":{"enabled":true,"types":"*/*"}}`, EngineNginx, proxydata.SiteTypeReverse, false, ``},
		{"未启用不校验参数", `{"hsts":{"enabled":false,"max_age":999999999}}`, EngineNginx, proxydata.SiteTypeReverse, false, ``},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Validate(mustParse(t, c.raw), c.engine, c.site, c.ssl)
			if c.wantErr == `` {
				if err != nil {
					t.Fatalf("期望通过，实际 %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("期望错误含 %q，实际 %v", c.wantErr, err)
			}
		})
	}
}

func TestCapabilitiesFor(t *testing.T) {
	has := func(list []Capability, key string) bool {
		for _, c := range list {
			if c.Key == key {
				return true
			}
		}
		return false
	}
	nginxReverse := CapabilitiesFor(EngineNginx, proxydata.SiteTypeReverse).Capabilities
	if !has(nginxReverse, CapHTTPSRedirect) || !has(nginxReverse, CapProxyTuning) {
		t.Fatalf("nginx 反代应含 https_redirect / proxy_tuning")
	}
	if has(nginxReverse, CapHotlink) {
		t.Fatalf("nginx 反代不应含防盗链")
	}
	caddyReverse := CapabilitiesFor(EngineCaddy, proxydata.SiteTypeReverse).Capabilities
	if has(caddyReverse, CapHTTPSRedirect) {
		t.Fatalf("caddy 不应下发 https_redirect")
	}
	if !has(caddyReverse, CapGzip) || !has(caddyReverse, CapCORS) {
		t.Fatalf("caddy 反代应含 gzip / cors")
	}
	static := CapabilitiesFor(EngineNginx, proxydata.SiteTypeStatic).Capabilities
	if !has(static, CapHotlink) || !has(static, CapRewrite) || has(static, CapProxyTuning) {
		t.Fatalf("静态站点能力集不符")
	}
	for _, e := range []Engine{EngineNginx, EngineCaddy} {
		if got := CapabilitiesFor(e, proxydata.SiteTypeTCP).Capabilities; len(got) != 0 {
			t.Fatalf("四层代理不应有任何高级能力（%s）", e)
		}
	}
	if got := CapabilitiesFor(EngineCaddy, proxydata.SiteTypeSub).Capabilities; len(got) != 0 {
		t.Fatalf("caddy 子网站 P0 不下发高级能力")
	}
}

func TestSuffix(t *testing.T) {
	if got := Suffix("0192abcd-1234-7000-8000-000000000000", "site"); got != "0192abcd" {
		t.Fatalf("UUID 前 8 位: %q", got)
	}
	if got := Suffix("", "my-site.com"); got != "my_site_com" {
		t.Fatalf("站点名清洗: %q", got)
	}
	if got := Suffix("", ""); got != "site" {
		t.Fatalf("全空回退: %q", got)
	}
}

func TestEngineFromTargetKey(t *testing.T) {
	cases := map[string]Engine{
		`nginx@native`:            EngineNginx,
		`openresty@docker:abc123`: EngineOpenResty,
		`caddy@native`:            EngineCaddy,
		``:                        EngineCaddy,
		`CADDY@native`:            EngineCaddy,
	}
	for key, want := range cases {
		if got := EngineFromTargetKey(key); got != want {
			t.Errorf("EngineFromTargetKey(%q) = %s, 期望 %s", key, got, want)
		}
	}
}
