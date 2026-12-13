// advanced_render_test.go 结构化高级配置的双引擎渲染单测（table-driven 断言关键指令）。
//
// 渲染方法为 ConfigSyncService（无状态 struct{}）上的纯渲染路径：
// 授权未启用、WAF 查询失败静默返回空，不依赖数据库与磁盘。
package configsync

import (
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

// advancedTestProxy 构造带高级配置的测试站点。
func advancedTestProxy(siteType proxydata.SiteType, advanced string) *proxydata.ReverseProxy {
	m := &proxydata.ReverseProxy{
		Name: "demo", Uuid: "0192abcd-1234-7000-8000-000000000000",
		Type: siteType, Domain: "demo.example.com", ListenPort: 80,
		AdvancedConfig: advanced,
	}
	m.ApplyDefaults()
	return m
}

// assertContains 断言渲染产物包含全部关键片段。
func assertContains(t *testing.T, content string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(content, want) {
			t.Errorf("渲染产物缺少 %q\n----\n%s", want, content)
		}
	}
}

func TestNginxReverseAdvanced(t *testing.T) {
	adv := `{
		"gzip":{"enabled":true,"min_length":1024,"types":"text/css application/json"},
		"ip_acl":{"mode":"deny","list":["1.2.3.4"]},
		"cors":{"enabled":true,"origins":["https://a.com","https://b.com"],"methods":["GET","POST"],"credentials":true,"max_age":600},
		"redirects":{"rules":[{"from":"/old","to":"https://new.example.com","code":301,"keep_uri":true}]},
		"rewrite":{"rules":[{"pattern":"^/a(.*)$","target":"/b$1","flag":"last"}]},
		"proxy_tuning":{"enabled":true,"connect_timeout":30,"read_timeout":120,"client_max_body_size":"50m","buffering":false}
	}`
	s := &ConfigSyncService{}
	content, err := s.renderNginxReverseSite(advancedTestProxy(proxydata.SiteTypeReverse, adv),
		[]string{"127.0.0.1:8080"}, NewRenderTarget("nginx"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content,
		"map $http_upgrade $connection_upgrade_0192abcd {", // WebSocket 升级 map（修复项）
		"proxy_set_header Connection $connection_upgrade_0192abcd;",
		"proxy_http_version 1.1;",
		"map $http_origin $cors_origin_0192abcd {",
		"gzip on;", "gzip_min_length 1024;", "gzip_types text/css application/json;",
		"deny 1.2.3.4;",
		"add_header Access-Control-Allow-Origin $cors_origin_0192abcd always;",
		"add_header Access-Control-Allow-Credentials \"true\" always;",
		"if ($request_method = OPTIONS) {",
		"rewrite ^/old(/.*)?$ https://new.example.com$request_uri permanent;",
		"rewrite ^/a(.*)$ /b$1 last;",
		"proxy_connect_timeout 30s;", "proxy_read_timeout 120s;",
		"client_max_body_size 50m;", "proxy_buffering off;",
	)
}

func TestNginxHTTPSRedirectServer(t *testing.T) {
	m := advancedTestProxy(proxydata.SiteTypeReverse, `{"https_redirect":{"enabled":true}}`)
	m.SslEnabled = enum.On
	m.ListenPort = 443
	s := &ConfigSyncService{}
	content, err := s.renderNginxReverseSite(m, []string{"127.0.0.1:8080"}, NewRenderTarget("nginx"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content, "listen 443 ssl;", "server {\n\tlisten 80;", "return 301 https://$host$request_uri;")
	// 非 443 监听：跳转目标带端口
	m.ListenPort = 8443
	content, err = s.renderNginxReverseSite(m, []string{"127.0.0.1:8080"}, NewRenderTarget("nginx"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content, "return 301 https://$host:8443$request_uri;")
}

func TestNginxStaticSPAHotlink(t *testing.T) {
	adv := `{
		"rewrite":{"spa":true},
		"hotlink":{"enabled":true,"allowed":["*.example.com"],"allow_empty":false,"extensions":["jpg","png"]}
	}`
	m := advancedTestProxy(proxydata.SiteTypeStatic, adv)
	m.SiteDir = "/www/wwwroot/demo"
	s := &ConfigSyncService{}
	content, err := s.renderNginxStaticSite(m, NewRenderTarget("nginx"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content,
		"location / {\n\t\ttry_files $uri $uri/ /index.html;\n\t}",
		"location ~* \\.(jpg|png)$ {",
		"valid_referers server_names *.example.com;",
		"if ($invalid_referer) {",
	)
	if strings.Contains(content, "none blocked") {
		t.Fatalf("allow_empty=false 不应输出 none blocked")
	}
}

func TestNginxPanelLayoutAdvanced(t *testing.T) {
	adv := `{"gzip":{"enabled":true},"proxy_tuning":{"enabled":true,"read_timeout":90}}`
	m := advancedTestProxy(proxydata.SiteTypeReverse, adv)
	target := RenderTarget{
		Kind: "nginx", ConfDir: "/etc/nginx/conf.d",
		SitesDir: "/www/sites", SitesLogical: "/www/sites",
	}
	s := &ConfigSyncService{}
	files, err := s.RenderForTarget(m, target)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("1Panel 布局应产出片段+主文件，实际 %d", len(files))
	}
	snippet, main := files[0].Content, files[1].Content
	assertContains(t, main, "gzip on;", "include /www/sites/demo.example.com/proxy/demo.conf;")
	assertContains(t, snippet, "proxy_read_timeout 90s;", "proxy_set_header Upgrade $http_upgrade;")
	// 1Panel 片段自带升级头，主文件不重复渲染 WebSocket map
	if strings.Contains(main, "map $http_upgrade") {
		t.Fatalf("1Panel 布局主文件不应渲染 WebSocket map")
	}
}

func TestCaddyReverseAdvanced(t *testing.T) {
	adv := `{
		"gzip":{"enabled":true,"min_length":2048},
		"hsts":{"enabled":true,"max_age":31536000,"include_subdomains":true},
		"ip_acl":{"mode":"allow","list":["10.0.0.0/8"]},
		"cors":{"enabled":true,"origins":["*"],"methods":["GET"]},
		"redirects":{"rules":[{"from":"/old","to":"https://new.example.com","code":302,"keep_uri":true}]},
		"proxy_tuning":{"enabled":true,"connect_timeout":15,"send_timeout":30,"read_timeout":60,"client_max_body_size":"1g","buffering":false}
	}`
	m := advancedTestProxy(proxydata.SiteTypeReverse, adv)
	m.SslEnabled = enum.On
	s := &ConfigSyncService{}
	content, err := s.renderReverseSite(m, []string{"127.0.0.1:8080"}, NewRenderTarget("caddy"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content,
		"encode gzip {", "minimum_length 2048",
		"header Strict-Transport-Security \"max-age=31536000; includeSubDomains\"",
		"not remote_ip 10.0.0.0/8", "respond @ipacl_other_0192abcd 403",
		"header Access-Control-Allow-Origin *",
		"respond @cors_preflight_0192abcd 204",
		"redir /old* \"https://new.example.com{uri}\" 302",
		"request_body {", "max_size 1GB",
		"reverse_proxy 127.0.0.1:8080 {",
		"dial_timeout 15s", "read_timeout 60s", "write_timeout 30s",
		"flush_interval -1",
		"tls internal", // 无证书自签兜底
	)
}

func TestCaddyStaticSPA(t *testing.T) {
	m := advancedTestProxy(proxydata.SiteTypeStatic, `{"rewrite":{"spa":true}}`)
	m.SiteDir = "/www/wwwroot/demo"
	m.IndexFiles = "index.html,index.htm"
	s := &ConfigSyncService{}
	content, err := s.renderStatic(m, NewRenderTarget("caddy"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content, "try_files {path} index.html index.htm /index.html", "file_server")
}

func TestCaddyTLSProtocolsBlock(t *testing.T) {
	m := advancedTestProxy(proxydata.SiteTypeReverse,
		`{"tls_options":{"enabled":true,"protocols":["TLSv1.2","TLSv1.3"]}}`)
	m.SslEnabled = enum.On
	m.SslAuto = enum.On
	s := &ConfigSyncService{}
	content, err := s.renderReverseSite(m, []string{"127.0.0.1:8080"}, NewRenderTarget("caddy"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content, "tls {", "protocols tls1.2 tls1.3")
}

func TestCaddyHotlink(t *testing.T) {
	adv := `{"hotlink":{"enabled":true,"allowed":["*.example.com","cdn.other.com"],"allow_empty":true,"extensions":["jpg"]}}`
	m := advancedTestProxy(proxydata.SiteTypeStatic, adv)
	m.SiteDir = "/www/wwwroot/demo"
	s := &ConfigSyncService{}
	content, err := s.renderStatic(m, NewRenderTarget("caddy"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content,
		"path *.jpg",
		"not header_regexp Referer ^https?://(([A-Za-z0-9-]+\\.)*example\\.com|cdn\\.other\\.com)(:[0-9]+)?(/.*)?$",
		"respond @hotlink_bad_0192abcd 403",
	)
	if strings.Contains(content, "header_regexp Referer .+") {
		t.Fatalf("allow_empty=true 不应追加非空断言")
	}
}

func TestCaddyRewritePlainPath(t *testing.T) {
	m := advancedTestProxy(proxydata.SiteTypeReverse,
		`{"rewrite":{"rules":[{"pattern":"/old.html","target":"/new.html"}]}}`)
	s := &ConfigSyncService{}
	content, err := s.renderReverseSite(m, []string{"127.0.0.1:8080"}, NewRenderTarget("caddy"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	assertContains(t, content, "rewrite /old.html /new.html")
}

func TestAdvancedEmptyLegacyShape(t *testing.T) {
	// 未配置高级能力：不出现任何结构化指令（WebSocket 修复除外）
	s := &ConfigSyncService{}
	m := advancedTestProxy(proxydata.SiteTypeReverse, ``)
	nginx, err := s.renderNginxReverseSite(m, []string{"127.0.0.1:8080"}, NewRenderTarget("nginx"))
	if err != nil {
		t.Fatalf("nginx 渲染失败: %v", err)
	}
	for _, absent := range []string{"gzip on;", "add_header", "rewrite ", "deny "} {
		if strings.Contains(nginx, absent) {
			t.Errorf("空高级配置不应渲染 %q", absent)
		}
	}
	caddy, err := s.renderReverseSite(m, []string{"127.0.0.1:8080"}, NewRenderTarget("caddy"))
	if err != nil {
		t.Fatalf("caddy 渲染失败: %v", err)
	}
	assertContains(t, caddy, "reverse_proxy 127.0.0.1:8080\n")
	for _, absent := range []string{"encode", "header ", "redir ", "respond "} {
		if strings.Contains(caddy, absent) {
			t.Errorf("空高级配置不应渲染 %q", absent)
		}
	}
}
