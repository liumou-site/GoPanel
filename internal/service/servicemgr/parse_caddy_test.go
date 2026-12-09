package servicemgr

import (
	"reflect"
	"strings"
	"testing"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// parse_caddy_test.go Caddyfile 站点提取器测试。

const caddyConf = `{
	debug
}

example.com {
	root * /srv/example
	reverse_proxy 127.0.0.1:8080
}

:8443 {
	respond "ok"
}

api.example.com:9000 {
	handle /v1/* {
		reverse_proxy 10.0.0.1:80
	}
}

(snippet) {
	gzip
}

*.wild.com {
	reverse_proxy @ws 127.0.0.1:7000
	reverse_proxy /health 127.0.0.1:7001
}`

func TestParseCaddySites(t *testing.T) {
	sites := parseCaddySites(caddyConf, `/etc/caddy/Caddyfile`)
	// 全局块与命名片段不计站点；共 4 个站点块
	if len(sites) != 4 {
		t.Fatalf("应解析出 4 个站点，实际 %d：%#v", len(sites), sites)
	}
}

func TestParseCaddyDomainSite(t *testing.T) {
	sites := parseCaddySites(caddyConf, ``)
	first := sites[0]
	if !reflect.DeepEqual(first.Domains, []string{`example.com`}) {
		t.Fatalf("域名不符: %#v", first.Domains)
	}
	if !reflect.DeepEqual(first.Roots, []string{`/srv/example`}) {
		t.Fatalf("root 取末位参数: %#v", first.Roots)
	}
	if !reflect.DeepEqual(first.Upstreams, []string{`127.0.0.1:8080`}) {
		t.Fatalf("reverse_proxy 提取不符: %#v", first.Upstreams)
	}
	if strings.Compare(first.Source, ``) != 0 {
		t.Fatalf("来源不符: %s", first.Source)
	}
}

func TestParseCaddyPortOnlySite(t *testing.T) {
	sites := parseCaddySites(caddyConf, ``)
	second := sites[1]
	if len(second.Domains) != 1 || strings.Compare(second.Domains[0], `(默认站点)`) != 0 {
		t.Fatalf(":端口站点无域名，应标记默认站点: %#v", second.Domains)
	}
	if !reflect.DeepEqual(second.Listen, []string{`8443`}) {
		t.Fatalf("端口提取不符: %#v", second.Listen)
	}
}

func TestParseCaddyDomainPortSite(t *testing.T) {
	sites := parseCaddySites(caddyConf, ``)
	third := sites[2]
	if !reflect.DeepEqual(third.Domains, []string{`api.example.com`}) {
		t.Fatalf("域名:端口站点域名不符: %#v", third.Domains)
	}
	if !reflect.DeepEqual(third.Listen, []string{`9000`}) {
		t.Fatalf("域名:端口站点端口不符: %#v", third.Listen)
	}
	// handle 子块内的 reverse_proxy 同样提取
	if !reflect.DeepEqual(third.Upstreams, []string{`10.0.0.1:80`}) {
		t.Fatalf("handle 子块 reverse_proxy 不符: %#v", third.Upstreams)
	}
}

func TestParseCaddyMatcherFiltered(t *testing.T) {
	sites := parseCaddySites(caddyConf, ``)
	last := sites[3]
	// 通配域名保留 *；带路径匹配器 / 与命名匹配器 @ 的后端被过滤
	if !reflect.DeepEqual(last.Domains, []string{`*.wild.com`}) {
		t.Fatalf("通配域名不符: %#v", last.Domains)
	}
	if !reflect.DeepEqual(last.Upstreams, []string{`127.0.0.1:7000`, `127.0.0.1:7001`}) {
		t.Fatalf("匹配器过滤不符: %#v", last.Upstreams)
	}
}

func TestCollectCaddyAddress(t *testing.T) {
	site := servicemgrdata.SiteInfo{Domains: []string{}, Listen: []string{}}
	collectCaddyAddress(`https://a.com`, &site)
	collectCaddyAddress(`b.com:8443`, &site)
	collectCaddyAddress(`:9000`, &site)
	if !reflect.DeepEqual(site.Domains, []string{`a.com`, `b.com`}) {
		t.Fatalf("地址解析域名不符: %#v", site.Domains)
	}
	if !reflect.DeepEqual(site.Listen, []string{`8443`, `9000`}) {
		t.Fatalf("地址解析端口不符: %#v", site.Listen)
	}
}
