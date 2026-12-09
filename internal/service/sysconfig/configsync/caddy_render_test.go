package configsync

import (
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
)

// caddy 渲染的空值兜底：reverse_proxy 参数为空的 Caddyfile 无法加载，
// 未绑定上游时须回退本机端口（与 nginx 渲染同口径）。
func TestRenderCaddyReverseFallbackDials(t *testing.T) {
	s := &ConfigSyncService{}
	cases := []struct {
		name string
		typ  string
		path string
	}{
		{`反向代理`, proxydata.SiteTypeReverse, `/`},
		{`子网站`, proxydata.SiteTypeSub, `/api`},
	}
	for _, c := range cases {
		proxy := &proxydata.ReverseProxy{
			Name:       `no-upstream`,
			Type:       c.typ,
			Domain:     `a.example.com`,
			ListenPort: 8080,
			Path:       c.path,
			Status:     `enabled`,
		}
		proxy.ApplyDefaults()
		out, err := s.renderReverseSite(proxy, nil)
		if err != nil {
			t.Fatalf("%s 渲染失败: %v", c.name, err)
		}
		if strings.Contains(out, "reverse_proxy \n") || strings.Contains(out, "reverse_proxy {") {
			t.Errorf("%s 未绑定上游时 reverse_proxy 参数不应为空，输出:\n%s", c.name, out)
		}
		if !strings.Contains(out, "reverse_proxy 127.0.0.1:8080") {
			t.Errorf("%s 应回退本机端口 127.0.0.1:8080，输出:\n%s", c.name, out)
		}
	}
}

// 绑定上游时 dial 原样输出（不触发兜底）。
func TestRenderCaddyReverseKeepsDials(t *testing.T) {
	s := &ConfigSyncService{}
	proxy := &proxydata.ReverseProxy{
		Name: `with-upstream`, Type: proxydata.SiteTypeReverse,
		Domain: `b.example.com`, ListenPort: 80, Status: `enabled`,
	}
	proxy.ApplyDefaults()
	out, err := s.renderReverseSite(proxy, []string{`10.0.0.1:9000`, `10.0.0.2:9000`})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(out, "reverse_proxy 10.0.0.1:9000 10.0.0.2:9000") {
		t.Errorf("应保留绑定上游 dial，输出:\n%s", out)
	}
}

// 四层代理缺端口 / 缺后端时回退占位值，避免生成无法加载的配置。
func TestRenderCaddyLayer4Fallback(t *testing.T) {
	s := &ConfigSyncService{}
	proxy := &proxydata.ReverseProxy{
		Name: `l4`, Type: proxydata.SiteTypeTCP, Status: `enabled`,
	}
	proxy.ApplyDefaults()
	out := s.renderLayer4(proxy)
	if strings.Contains(out, ":0 {") {
		t.Errorf("端口缺失时不应渲染 :0，输出:\n%s", out)
	}
	if !strings.Contains(out, `route @m { proxy 127.0.0.1:1 }`) {
		t.Errorf("后端目标缺失时应回退占位地址，输出:\n%s", out)
	}
	if !strings.Contains(out, `@m proxy tcp`) {
		t.Errorf("协议缺失时应回退 tcp，输出:\n%s", out)
	}
}

// 反向代理空 dial 兜底纯函数：与 nginx 渲染同源。
func TestReverseDialsOrFallback(t *testing.T) {
	proxy := &proxydata.ReverseProxy{ListenPort: 8080}
	if got := reverseDialsOrFallback(proxy, []string{`a:1`}); len(got) != 1 || strings.Compare(got[0], `a:1`) != 0 {
		t.Errorf("有 dial 时应原样返回，得到 %v", got)
	}
	got := reverseDialsOrFallback(proxy, nil)
	if len(got) != 1 || strings.Compare(got[0], `127.0.0.1:8080`) != 0 {
		t.Errorf("空 dial 应回退 127.0.0.1:8080，得到 %v", got)
	}
	// 端口缺失回退 80
	got = reverseDialsOrFallback(&proxydata.ReverseProxy{}, nil)
	if len(got) != 1 || strings.Compare(got[0], `127.0.0.1:80`) != 0 {
		t.Errorf("端口缺失应回退 127.0.0.1:80，得到 %v", got)
	}
}
