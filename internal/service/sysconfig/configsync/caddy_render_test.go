package configsync

import (
	"runtime"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// caddy 渲染的空值兜底：reverse_proxy 参数为空的 Caddyfile 无法加载，
// 未绑定上游时须回退本机端口（与 nginx 渲染同口径）。
func TestRenderCaddyReverseFallbackDials(t *testing.T) {
	s := &ConfigSyncService{}
	cases := []struct {
		name string
		typ  proxydata.SiteType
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
			Status:     enum.Enabled,
		}
		proxy.ApplyDefaults()
		out, err := s.renderReverseSite(proxy, nil, NewRenderTarget(`caddy`))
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
		Domain: `b.example.com`, ListenPort: 80, Status: enum.Enabled,
	}
	proxy.ApplyDefaults()
	out, err := s.renderReverseSite(proxy, []string{`10.0.0.1:9000`, `10.0.0.2:9000`}, NewRenderTarget(`caddy`))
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
	// 已绑定上游但组内没有启用节点：不得回退本机端口（避免流量绕回网关自身）
	bound := &proxydata.ReverseProxy{ListenPort: 8080, UpstreamUuid: `up-uuid`}
	if got := reverseDialsOrFallback(bound, nil); len(got) != 0 {
		t.Errorf("已绑定上游且无节点时应保持空 dial，得到 %v", got)
	}
}

// Docker 形态的 Caddy 静态站：root 必须写容器内逻辑路径，不能写宿主机路径。
func TestRenderCaddyStaticDockerRoot(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("断言 POSIX 路径输出形态（目标环境 Linux），Windows 下跳过")
	}
	proxy := &proxydata.ReverseProxy{
		Name: `docker-static`, Type: proxydata.SiteTypeStatic,
		Domain: `static.example.com`, ListenPort: 8081,
		SiteDir: `/host/www/static`, IndexFiles: `index.html`, Status: `enabled`,
	}
	target := RenderTarget{
		Kind: `caddy`, RunMode: `docker`,
		Mounts: []servicemgrdata.MountInfo{{Type: `bind`, Source: `/host/www`, Destination: `/srv/www`}},
	}
	out, err := (&ConfigSyncService{}).renderStatic(proxy, target)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(out, `root * /srv/www/static`) {
		t.Errorf("静态站 root 应写容器内路径，输出:\n%s", out)
	}
	if strings.Contains(out, `reverse_proxy`) {
		t.Errorf("静态站不应渲染 reverse_proxy，输出:\n%s", out)
	}
}

// 未被容器挂载的静态目录要在渲染阶段报错，避免生成 404 配置。
func TestRenderCaddyStaticDockerRootNotMounted(t *testing.T) {
	proxy := &proxydata.ReverseProxy{
		Name: `unmapped`, Type: proxydata.SiteTypeStatic,
		SiteDir: `/host/www/static`, Status: `enabled`,
	}
	target := RenderTarget{
		Kind: `caddy`, RunMode: `docker`,
		Mounts: []servicemgrdata.MountInfo{{Type: `bind`, Source: `/other`, Destination: `/srv`}},
	}
	if _, err := (&ConfigSyncService{}).renderStatic(proxy, target); err == nil {
		t.Fatal("目录未挂载时应返回错误")
	} else if !strings.Contains(err.Error(), `未被目标容器挂载`) {
		t.Fatalf("错误信息应指明未挂载，实际: %v", err)
	}
}

// 通用预览/导出无落盘上下文，静态 root 保持用户填写的宿主机路径。
func TestRenderCaddyStaticGenericRootUnchanged(t *testing.T) {
	proxy := &proxydata.ReverseProxy{
		Name: `generic-static`, Type: proxydata.SiteTypeStatic,
		Domain: `static.example.com`, SiteDir: `/host/www/static`, Status: `enabled`,
	}
	out, err := (&ConfigSyncService{}).RenderFor(proxy, `caddy`)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(out, `root * /host/www/static`) {
		t.Errorf("通用预览 root 不应改写，输出:\n%s", out)
	}
}

// 自动签发（ssl_auto=on）：不输出 tls 指令，交由 Caddy 按域名自动 ACME。
func TestRenderCaddyAutoSsl(t *testing.T) {
	proxy := &proxydata.ReverseProxy{
		Name: `auto-ssl`, Type: proxydata.SiteTypeReverse,
		Domain: `auto.example.com`, ListenPort: 443,
		SslEnabled: `on`, SslAuto: `on`, Status: `enabled`,
	}
	proxy.ApplyDefaults()
	out, err := (&ConfigSyncService{}).renderReverseSite(proxy, nil, NewRenderTarget(`caddy`))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Contains(out, "tls ") {
		t.Errorf("自动签发不应输出 tls 指令，输出:\n%s", out)
	}
	if !strings.Contains(out, "auto.example.com {") {
		t.Errorf("应以域名地址建站（Caddy 自动 HTTPS），输出:\n%s", out)
	}
}

// docker 形态的 Caddy 固定监听容器内 80/443（宿主端口由 compose 映射），
// 站点地址不能写宿主端口，否则容器内监听一个未发布端口、站点对外不可达。
func TestCaddyDockerSiteAddress(t *testing.T) {
	docker := RenderTarget{Kind: `caddy`, RunMode: servicemgrdata.ModeDocker}
	native := RenderTarget{Kind: `caddy`, RunMode: servicemgrdata.ModeNative}

	httpSite := &proxydata.ReverseProxy{Domain: `a.com`, ListenPort: 18082}
	if got := caddySiteAddress(httpSite, docker); strings.Compare(got, `http://a.com`) != 0 {
		t.Errorf(`docker HTTP 站点应渲染为 http://a.com，得到 %q`, got)
	}
	if got := caddySiteAddress(httpSite, native); strings.Compare(got, `a.com:18082`) != 0 {
		t.Errorf(`native 站点应保留宿主端口，得到 %q`, got)
	}

	httpsSite := &proxydata.ReverseProxy{Domain: `a.com`, ListenPort: 18442, SslEnabled: `on`}
	if got := caddySiteAddress(httpsSite, docker); strings.Compare(got, `a.com`) != 0 {
		t.Errorf(`docker HTTPS 站点应渲染为裸域名（:443），得到 %q`, got)
	}

	noDomain := &proxydata.ReverseProxy{ListenPort: 18082}
	if got := caddySiteAddress(noDomain, docker); strings.Compare(got, `:80`) != 0 {
		t.Errorf(`docker 无域名 HTTP 站点应渲染为 :80，得到 %q`, got)
	}

	explicit := &proxydata.ReverseProxy{Domain: `a.com:9999`, ListenPort: 18082}
	if got := caddySiteAddress(explicit, docker); strings.Compare(got, `a.com:9999`) != 0 {
		t.Errorf(`用户显式端口应原样保留，得到 %q`, got)
	}
}
