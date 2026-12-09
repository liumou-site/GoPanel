// parse_nginx_include_test.go server 块 include 片段跟随的解析单测。
// 模拟 1Panel 站点布局：主配置 server 块只留 include 行，反代 location
// 拆在 sites/<域名>/proxy/*.conf 片段里——解析应合并出反代后端。
package servicemgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
)

// onePanelFixture 构造 1Panel 站点布局文件树，返回（宿主机 www 根, conf.d 目录）。
// logical=true 时 server 配置内的 include 写容器逻辑路径（/www/...，docker 形态），
// 否则写宿主机绝对路径（native 1Panel 的实际写法）。
func onePanelFixture(t *testing.T, logical bool) (string, string) {
	t.Helper()
	base := t.TempDir()
	confDir := filepath.Join(base, `conf.d`)
	proxyDir := filepath.Join(base, `sites`, `harness.dev.liumou.site`, `proxy`)
	for _, dir := range []string{confDir, proxyDir, filepath.Join(base, `sites`, `harness.dev.liumou.site`, `index`)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	includePrefix := filepath.Join(base, `sites`)
	if logical {
		includePrefix = `/www/sites`
	}
	serverConf := `server {
    listen 80;
    server_name harness.dev.liumou.site;
    index index.php index.html index.htm;
    access_log /www/sites/harness.dev.liumou.site/log/access.log main;
    root /www/sites/harness.dev.liumou.site/index;
    include ` + includePrefix + `/harness.dev.liumou.site/proxy/*.conf;
}
`
	proxyConf := `location ^~ / {
    proxy_pass http://127.0.0.1:3080;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $http_connection;
    proxy_http_version 1.1;
}
`
	for path, content := range map[string]string{
		filepath.Join(confDir, `harness.dev.liumou.site.conf`): serverConf,
		filepath.Join(proxyDir, `root.conf`):                   proxyConf,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return base, confDir
}

func TestParseNativeSitesFollowsIncludes(t *testing.T) {
	_, confDir := onePanelFixture(t, false)
	svc := &Service{}
	cfg := &servicemgrdata.ConfigInfo{
		SiteDirs: []servicemgrdata.ConfigDir{{
			Path:     confDir,
			HostPath: confDir,
			Files:    []string{`harness.dev.liumou.site.conf`},
		}},
	}
	sites := svc.parseNativeSites(&servicemgrdata.Entry{Name: `openresty`}, cfg)
	if len(sites) != 1 {
		t.Fatalf("应解析出 1 个站点，得到 %d", len(sites))
	}
	site := sites[0]
	if len(site.Domains) != 1 || strings.Compare(site.Domains[0], `harness.dev.liumou.site`) != 0 {
		t.Errorf("域名解析错误: %v", site.Domains)
	}
	// 关键断言：include 片段里的 proxy_pass 后端被合并进站点（否则 1Panel
	// 反代站会被误判为静态站且丢失后端）
	if len(site.Upstreams) != 1 || strings.Compare(site.Upstreams[0], `127.0.0.1:3080`) != 0 {
		t.Errorf("应合并 include 片段中的反代后端，得到 %v", site.Upstreams)
	}
	if len(site.Roots) != 1 || strings.Compare(site.Roots[0], `/www/sites/harness.dev.liumou.site/index`) != 0 {
		t.Errorf("站点根目录解析错误: %v", site.Roots)
	}
}

func TestParseDockerSitesFollowsIncludes(t *testing.T) {
	base, _ := onePanelFixture(t, true)
	svc := &Service{}
	// 1Panel openresty 容器的两组挂载：站点根整体挂 /www，conf.d 单独挂逻辑配置目录
	c := &container.Summary{ID: `c1`, Mounts: []container.MountPoint{
		{Type: `bind`, Source: base, Destination: `/www`},
		{Type: `bind`, Source: filepath.Join(base, `conf.d`), Destination: `/usr/local/openresty/nginx/conf/conf.d`},
	}}
	logicalConf := `/usr/local/openresty/nginx/conf/conf.d`
	// 宿主机 conf.d = base/conf.d，经「主配置单文件挂载」映射到容器内逻辑路径
	cfg := &servicemgrdata.ConfigInfo{
		SiteDirs: []servicemgrdata.ConfigDir{{
			Path:     logicalConf,
			HostPath: filepath.Join(base, `conf.d`),
			Files:    []string{`harness.dev.liumou.site.conf`},
		}},
	}
	sites := svc.parseDockerSites(&servicemgrdata.Entry{Name: `openresty`}, c, cfg)
	if len(sites) != 1 {
		t.Fatalf("应解析出 1 个站点，得到 %d", len(sites))
	}
	// 片段模式 /www/sites/.../proxy/*.conf 经挂载映射到宿主机后读取
	if len(sites[0].Upstreams) != 1 || strings.Compare(sites[0].Upstreams[0], `127.0.0.1:3080`) != 0 {
		t.Errorf("容器模式应经挂载映射读取 include 片段，得到 %v", sites[0].Upstreams)
	}
}

func TestNginxServerSnippetsIgnoresNonSiteIncludes(t *testing.T) {
	// 非 *.conf glob 的 include（公共引入）不跟随
	conf := `server {
    listen 80;
    server_name a.com;
    include mime.types;
    include /etc/nginx/conf.d/common.conf;
    include /www/sites/a.com/proxy/*.conf;
}`
	read := func(source, pattern string) []nginxSnippet {
		if strings.Compare(pattern, `/www/sites/a.com/proxy/*.conf`) != 0 {
			t.Errorf("不应跟随非站点片段 include: %q", pattern)
		}
		return []nginxSnippet{{path: pattern, content: `location / { proxy_pass http://127.0.0.1:80; }`}}
	}
	sites := parseNginxSitesWithIncludes(conf, `/etc/nginx/nginx.conf`, read)
	if len(sites) != 1 || len(sites[0].Upstreams) != 1 {
		t.Fatalf("站点片段反代应被合并: %+v", sites)
	}
}
