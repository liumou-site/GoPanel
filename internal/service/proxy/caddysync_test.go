// caddysync_test.go caddy 官方解析器链路的单元测试：内嵌站点块拆分 / 地址解析 / 站点信息提取。
package proxy

import (
	"strings"
	"testing"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

const testCaddyfile = `# 顶部注释（应保留在主配置）
example.com {
	root * /var/www/example
	file_server
}

:8080 {
	respond "ok"
}

api.example.com {
	reverse_proxy /api/* 127.0.0.1:9000
}
`

func parseTestBlocks(t *testing.T, content string) []caddyfile.ServerBlock {
	t.Helper()
	blocks, err := caddyfile.Parse("Caddyfile", []byte(content))
	if err != nil {
		t.Fatalf(`解析 Caddyfile 失败: %v`, err)
	}
	return blocks
}

func TestSplitEmbeddedBlocks(t *testing.T) {
	blocks := parseTestBlocks(t, testCaddyfile)
	if len(blocks) != 3 {
		t.Fatalf(`站点块数量异常: %d`, len(blocks))
	}
	newMain, fragments, err := splitEmbeddedBlocks(testCaddyfile, blocks)
	if err != nil {
		t.Fatalf(`拆分失败: %v`, err)
	}
	if len(fragments) != 3 {
		t.Fatalf(`片段数量异常: %v`, fragments)
	}
	for _, name := range []string{`example.com.caddyfile`, `default-8080.caddyfile`, `api.example.com.caddyfile`} {
		if _, ok := fragments[name]; !ok {
			t.Fatalf(`缺少片段 %s: %v`, name, fragments)
		}
	}
	// 片段内容完整（含指令与子块）
	if !strings.Contains(fragments["example.com.caddyfile"], `root * /var/www/example`) {
		t.Fatalf(`片段内容缺失 root 指令: %q`, fragments["example.com.caddyfile"])
	}
	if !strings.Contains(fragments["api.example.com.caddyfile"], `127.0.0.1:9000`) {
		t.Fatalf(`片段内容缺失反代后端: %q`, fragments["api.example.com.caddyfile"])
	}
	// 主配置不再含站点块，顶部注释保留
	if strings.Contains(newMain, `example.com {`) || strings.Contains(newMain, `:8080 {`) {
		t.Fatalf(`主配置仍残留站点块: %q`, newMain)
	}
	if !strings.Contains(newMain, `# 顶部注释`) {
		t.Fatalf(`主配置顶部注释丢失: %q`, newMain)
	}
	// 每个片段可独立通过官方解析器（括号配平、站点块完整）
	for name, content := range fragments {
		if _, err := caddyfile.Parse(name, []byte(content)); err != nil {
			t.Fatalf(`片段 %s 无法独立解析: %v`, name, err)
		}
	}
	// 拆分后的主配置同样可解析且无站点块
	rest := parseTestBlocks(t, newMain)
	if len(rest) != 0 {
		t.Fatalf(`拆分后主配置仍有 %d 个站点块`, len(rest))
	}
}

func TestSiteInfoFromBlock(t *testing.T) {
	blocks := parseTestBlocks(t, testCaddyfile)
	if strings.Compare(blocks[0].Keys[0].Text, `example.com`) != 0 {
		t.Fatalf(`站点块顺序异常`)
	}
	site, ok := siteInfoFromBlock(&blocks[0], `/etc/caddy/example.com.caddyfile`)
	if !ok {
		t.Fatal(`站点块应可提取`)
	}
	if len(site.Domains) != 1 || strings.Compare(site.Domains[0], `example.com`) != 0 {
		t.Fatalf(`域名提取异常: %v`, site.Domains)
	}
	if len(site.Roots) != 1 || strings.Compare(site.Roots[0], `/var/www/example`) != 0 {
		t.Fatalf(`根目录提取异常: %v`, site.Roots)
	}
	if len(site.Upstreams) != 0 {
		t.Fatalf(`静态站点不应有反代后端: %v`, site.Upstreams)
	}
	// 反代站点：带路径匹配器的 reverse_proxy 取首个非匹配器参数
	site2, ok := siteInfoFromBlock(&blocks[2], `/etc/caddy/api.caddyfile`)
	if !ok || len(site2.Upstreams) != 1 || strings.Compare(site2.Upstreams[0], `127.0.0.1:9000`) != 0 {
		t.Fatalf(`反代后端提取异常: %v`, site2.Upstreams)
	}
}

func TestParseCaddyKey(t *testing.T) {
	cases := []struct {
		key  string
		host string
		port string
	}{
		{`example.com`, `example.com`, ``},
		{`https://example.com`, `example.com`, ``},
		{`example.com:8443`, `example.com`, `8443`},
		{`:8080`, ``, `8080`},
		{`http://a.example.com:8080/`, `a.example.com`, `8080`},
		{`*.example.com`, `*.example.com`, ``},
	}
	for _, c := range cases {
		host, port := parseCaddyKey(c.key)
		if strings.Compare(host, c.host) != 0 || strings.Compare(port, c.port) != 0 {
			t.Fatalf(`parseCaddyKey(%q) = (%q, %q), 期望 (%q, %q)`, c.key, host, port, c.host, c.port)
		}
	}
}

func TestSiteFileName(t *testing.T) {
	if got := siteFileName(`/etc/caddy/example.com.caddyfile`); strings.Compare(got, `example.com`) != 0 {
		t.Fatalf(`siteFileName = %q`, got)
	}
	if got := siteFileName(`/etc/nginx/conf.d/web.conf.disabled`); strings.Compare(got, `web`) != 0 {
		t.Fatalf(`siteFileName(停用改名) = %q`, got)
	}
}
