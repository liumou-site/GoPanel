package servicemgr

import (
	"reflect"
	"strings"
	"testing"
)

// parse_nginx_test.go NGINX 站点提取器测试。

const nginxConf = `user www-data;
http {
	upstream backend {
		server 10.0.0.1:8080;
		server 10.0.0.2:8080 weight=2;
	}
	server {
		listen 80;
		server_name example.com www.example.com;
		root /var/www/example;
		location /api/ {
			proxy_pass http://backend;
		}
	}
	server {
		listen 0.0.0.0:8443 ssl;
		server_name _;
		location ~ \.php$ {
			fastcgi_pass unix:/run/php.sock;
		}
	}
}`

func TestParseNginxSites(t *testing.T) {
	sites := parseNginxSites(nginxConf, `/etc/nginx/nginx.conf`)
	if len(sites) != 2 {
		t.Fatalf("应解析出 2 个站点，实际 %d", len(sites))
	}
	first := sites[0]
	if !reflect.DeepEqual(first.Domains, []string{`example.com`, `www.example.com`}) {
		t.Fatalf("域名提取不符: %#v", first.Domains)
	}
	if !reflect.DeepEqual(first.Listen, []string{`80`}) {
		t.Fatalf("监听端口提取不符: %#v", first.Listen)
	}
	if !reflect.DeepEqual(first.Roots, []string{`/var/www/example`}) {
		t.Fatalf("根目录提取不符: %#v", first.Roots)
	}
	if strings.Compare(first.Source, `/etc/nginx/nginx.conf`) != 0 {
		t.Fatalf("来源文件不符: %s", first.Source)
	}
}

func TestParseNginxUpstreamExpansion(t *testing.T) {
	sites := parseNginxSites(nginxConf, ``)
	backend := sites[0].Upstreams
	// upstream 组展开为节点列表（weight 参数截去）
	want := []string{`10.0.0.1:8080`, `10.0.0.2:8080`}
	if !reflect.DeepEqual(backend, want) {
		t.Fatalf("upstream 展开不符: %#v", backend)
	}
}

func TestParseNginxFastcgiAndDirectProxy(t *testing.T) {
	sites := parseNginxSites(nginxConf, ``)
	second := sites[1]
	// fastcgi_pass 以 fastcgi: 前缀归入 Upstreams
	if !reflect.DeepEqual(second.Upstreams, []string{`fastcgi:unix:/run/php.sock`}) {
		t.Fatalf("fastcgi 提取不符: %#v", second.Upstreams)
	}
	// 0.0.0.0:8443 → 8443
	if !reflect.DeepEqual(second.Listen, []string{`8443`}) {
		t.Fatalf("带地址的 listen 提取不符: %#v", second.Listen)
	}
}

func TestParseNginxDefaultSite(t *testing.T) {
	// 无 server_name 的 server 块标记为默认站点
	sites := parseNginxSites("server {\n listen 8080;\n root /srv;\n}", ``)
	if len(sites) != 1 || strings.Compare(sites[0].Domains[0], `(默认站点)`) != 0 {
		t.Fatalf("默认站点标记不符: %#v", sites)
	}
}

func TestParseNginxProxyPassTargetStrip(t *testing.T) {
	// proxy_pass 去协议头与路径；未命中 upstream 时取主机:端口
	conf := "server {\n server_name a.com;\n location / {\n  proxy_pass https://127.0.0.1:9000/api/;\n }\n}"
	sites := parseNginxSites(conf, ``)
	if !reflect.DeepEqual(sites[0].Upstreams, []string{`127.0.0.1:9000`}) {
		t.Fatalf("proxy_pass 目标解析不符: %#v", sites[0].Upstreams)
	}
}

func TestParseNginxLocationRootAndAlias(t *testing.T) {
	// location 内的 root / alias 归入站点根目录
	conf := "server {\n server_name a.com;\n location /static/ {\n  alias /data/static;\n }\n}"
	sites := parseNginxSites(conf, ``)
	if !reflect.DeepEqual(sites[0].Roots, []string{`/data/static`}) {
		t.Fatalf("location alias 提取不符: %#v", sites[0].Roots)
	}
}

func TestNginxListenPortVariants(t *testing.T) {
	cases := map[string]string{
		`80`:           `80`,
		`0.0.0.0:8080`: `8080`,
		`[::]:9090`:    `9090`,
		`[::]`:         ``,
		`unix:/x`:      ``,
	}
	for addr, want := range cases {
		if got := nginxListenPort(addr); strings.Compare(got, want) != 0 {
			t.Errorf("nginxListenPort(%q) = %q, want %q", addr, got, want)
		}
	}
}
