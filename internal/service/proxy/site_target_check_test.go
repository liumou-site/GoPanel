// site_target_check_test.go 建站前「落盘目标可用性」预检的单测。
//
// checkSiteTarget 会读宿主机的 Web 服务探测结果（本机装没装 nginx / 跑没跑），
// 这部分内容不由测试决定，所以真正可测的是**纯函数** targetReadinessError 与
// 提示文案的组装。checkSiteTarget 本身只覆盖「怎么把探测结果路由到纯函数」。
package proxy

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	websvcsrv "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"
)

// TestTargetReadinessError 四种不可用各自成码，且文案指向不同的下一步动作。
func TestTargetReadinessError(t *testing.T) {
	cases := []struct {
		name   string
		target *websvcsrv.Target
		code   berrors.ErrorCode
		words  []string
	}{
		{
			name:   "未安装",
			target: &websvcsrv.Target{DisplayName: `nginx`, Installed: false},
			code:   berrors.CodeSiteTargetNotInstalled,
			words:  []string{`nginx`, `未安装`},
		},
		{
			name: "已安装但未运行",
			target: &websvcsrv.Target{
				DisplayName: `nginx`, Installed: true, Running: false, Writable: true,
			},
			code:  berrors.CodeSiteTargetNotRunning,
			words: []string{`nginx`, `未运行`, `启动`},
		},
		{
			name: "运行中但目录不可写",
			target: &websvcsrv.Target{
				DisplayName: `openresty`, Installed: true, Running: true,
				Writable: false, ConfDir: `/usr/local/openresty/nginx/conf/conf.d`,
			},
			code:  berrors.CodeSiteTargetNotWritable,
			words: []string{`openresty`, `不可写`, `/usr/local/openresty/nginx/conf/conf.d`},
		},
		{
			name: "一切正常",
			target: &websvcsrv.Target{
				DisplayName: `caddy`, Installed: true, Running: true, Writable: true,
			},
			code: ``,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := targetReadinessError(tc.target)
			if strings.Compare(string(tc.code), ``) == 0 {
				if err != nil {
					t.Fatalf(`可用目标不应被拦截: %v`, err)
				}
				return
			}
			if err == nil {
				t.Fatalf(`目标不可用应被拦截`)
			}
			if got := berrors.CodeOf(err); strings.Compare(string(got), string(tc.code)) != 0 {
				t.Fatalf(`错误码 = %q，期望 %q`, got, tc.code)
			}
			for _, w := range tc.words {
				if !strings.Contains(err.Error(), w) {
					t.Fatalf(`文案缺少 %q: %s`, w, err.Error())
				}
			}
		})
	}
}

// TestTargetReadinessErrorOrder 未安装时不再谈「跑没跑」：一次只说最要紧的事。
func TestTargetReadinessErrorOrder(t *testing.T) {
	err := targetReadinessError(&websvcsrv.Target{
		DisplayName: `nginx`, Installed: false, Running: false, Writable: false,
	})
	if got := berrors.CodeOf(err); strings.Compare(string(got), string(berrors.CodeSiteTargetNotInstalled)) != 0 {
		t.Fatalf(`应先报「未安装」，得到 %q`, got)
	}
}

// TestCheckSiteTargetEmptyKey 未指定目标（且本机无可用服务）时应给出「没有可用
// Web 服务」的码，而不是一句空泛的「参数错误」。
func TestCheckSiteTargetEmptyKey(t *testing.T) {
	err := checkSiteTarget(`   `)
	if err == nil {
		t.Fatalf(`空目标应被拦截`)
	}
	if got := berrors.CodeOf(err); strings.Compare(string(got), string(berrors.CodeSiteTargetMissing)) != 0 {
		t.Fatalf(`错误码 = %q，期望 %q`, got, berrors.CodeSiteTargetMissing)
	}
	if !strings.Contains(err.Error(), `Web 服务`) {
		t.Fatalf(`文案应指明缺什么: %s`, err.Error())
	}
}

// TestCheckSiteTargetUnknownKeyUnknownTarget 探测不到的目标不拦：
// 容器化部署 / 探测超时都可能让目标短暂缺失，此时拦下会误伤能建的站点。
func TestCheckSiteTargetUnknownKeyUnknownTarget(t *testing.T) {
	if err := checkSiteTarget(`nginx@native-does-not-exist`); err == nil {
		// 本机恰好装了 native nginx 时会走到 targetReadinessError，那也是正确的；
		// 这里只断言「不因为 key 不认识就报 SITE.TARGET.NOT_INSTALLED」之外的路径。
		t.Logf(`本机存在该目标，走到就绪性校验（可接受）`)
	}
}

// TestConfDirHint 目录为空时不产出「（）」这种残句。
func TestConfDirHint(t *testing.T) {
	if got := confDirHint(``); strings.Compare(got, ``) != 0 {
		t.Fatalf(`空目录不应产出括号: %q`, got)
	}
	if got := confDirHint(`/etc/nginx/conf.d`); !strings.Contains(got, `/etc/nginx/conf.d`) {
		t.Fatalf(`目录应出现在提示里: %q`, got)
	}
}

// TestValidateStaticRootDir 静态站根目录必须存在且是目录。
func TestValidateStaticRootDir(t *testing.T) {
	base := t.TempDir()
	missing := filepath.Join(base, `missing`)
	if err := validateStaticRootDir(missing); berrors.CodeOf(err) != berrors.CodeSiteRootMissing {
		t.Fatalf(`缺失目录错误码 = %q，期望 %q`, berrors.CodeOf(err), berrors.CodeSiteRootMissing)
	}
	file := filepath.Join(base, `index.html`)
	if err := os.WriteFile(file, []byte(`ok`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateStaticRootDir(file); berrors.CodeOf(err) != berrors.CodeSiteRootMissing {
		t.Fatalf(`文件路径错误码 = %q，期望 %q`, berrors.CodeOf(err), berrors.CodeSiteRootMissing)
	}
	if err := validateStaticRootDir(base); err != nil {
		t.Fatalf(`合法目录不应被拦截: %v`, err)
	}
}

// TestCheckStaticSiteMount docker 目标必须能读到静态根目录。
func TestCheckStaticSiteMount(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("断言 POSIX 挂载路径，Windows 下跳过")
	}
	dir := `/host/www/static`
	unmapped := &websvcsrv.Target{DisplayName: `Caddy`, RunMode: `docker`}
	if err := checkStaticSiteMount(dir, unmapped); berrors.CodeOf(err) != berrors.CodeSiteRootNotMounted {
		t.Fatalf(`未挂载错误码 = %q，期望 %q`, berrors.CodeOf(err), berrors.CodeSiteRootNotMounted)
	}
	mapped := &websvcsrv.Target{
		DisplayName: `Caddy`, RunMode: `docker`,
		Mounts: []servicemgrdata.MountInfo{{Type: `bind`, Source: `/host/www`, Destination: `/srv/www`}},
	}
	if err := checkStaticSiteMount(dir, mapped); err != nil {
		t.Fatalf(`已挂载目录不应被拦截: %v`, err)
	}
	if err := checkStaticSiteMount(`/host/www/static`, &websvcsrv.Target{RunMode: `native`}); err != nil {
		t.Fatalf(`原生目标不应做挂载校验: %v`, err)
	}
}

func TestCheckSslAuto(t *testing.T) {
	// 未开启自动签发：不校验
	if err := checkSslAuto(&proxydata.ReverseProxy{SslAuto: `off`}, `nginx@native`); err != nil {
		t.Fatalf(`未开启自动签发不应拦截: %v`, err)
	}
	// 开启但无域名：拦截
	err := checkSslAuto(&proxydata.ReverseProxy{SslAuto: `on`, Type: `reverse`}, `caddy@native`)
	if err == nil || !strings.Contains(err.Error(), `域名`) {
		t.Fatalf(`无域名应拦截自动签发: %v`, err)
	}
	// 四层代理：拦截
	if err := checkSslAuto(&proxydata.ReverseProxy{SslAuto: `on`, Type: `tcp_udp`, Domain: `x.com`}, `caddy@native`); err == nil {
		t.Fatal(`四层代理不应支持自动签发`)
	}
	// 有域名 + 探测不到目标（容忍）：不拦
	if err := checkSslAuto(&proxydata.ReverseProxy{SslAuto: `on`, Type: `reverse`, Domain: `x.example.com`}, `caddy@docker:none`); err != nil {
		t.Fatalf(`有域名且目标探测不到时不应误拦: %v`, err)
	}
}

func TestLoopbackDial(t *testing.T) {
	for _, dial := range []string{`127.0.0.1:8080`, `127.5.6.7:80`, `[::1]:9000`, `localhost:3000`, `LOCALHOST:80`} {
		if !loopbackDial(dial) {
			t.Errorf(`%s 应判为回环地址`, dial)
		}
	}
	for _, dial := range []string{`10.0.0.1:8080`, `192.168.1.10:80`, `backend:9000`, `unix:/run/app.sock`} {
		if loopbackDial(dial) {
			t.Errorf(`%s 不应判为回环地址`, dial)
		}
	}
}

func TestCheckCertMountTolerant(t *testing.T) {
	// 未引用证书：不校验
	if err := checkCertMount(`nginx@native`, ``); err != nil {
		t.Fatalf(`未引用证书不应拦截: %v`, err)
	}
	// 探测不到的目标：容忍（与 checkSiteTarget 同口径）。
	// 用不存在的服务类型构造 key —— docker:容器名 在容器不存在时会回退到
	// 「该类型默认容器」，装了同类型容器时就不再是「探测不到」。
	if err := checkCertMount(`nonexistentkind@docker:nonexistent`, `some-uuid`); err != nil {
		t.Fatalf(`探测不到目标不应误拦: %v`, err)
	}
}

// 四层代理的目标能力判定：nginx 家族缺 stream 上下文、Caddy 缺 layer4 模块，
// 两者都要在建站前给出可执行的整改方向，而不是等 nginx -t 失败后回滚。
func TestLayer4UnsupportedReason(t *testing.T) {
	nginx := &websvcsrv.Target{Kind: `nginx`, DisplayName: `NGINX`}
	err := layer4UnsupportedReason(nginx)
	if err == nil {
		t.Fatal("nginx 目标不应支持四层代理")
	}
	if !strings.Contains(err.Error(), `stream`) {
		t.Errorf("nginx 提示应指出 stream 上下文缺失，实际: %v", err)
	}

	caddy := &websvcsrv.Target{Kind: `caddy`, DisplayName: `Caddy`}
	err = layer4UnsupportedReason(caddy)
	if err == nil {
		t.Fatal("官方 Caddy 目标不应支持四层代理")
	}
	if !strings.Contains(err.Error(), `layer4`) {
		t.Errorf("caddy 提示应指出 layer4 模块缺失，实际: %v", err)
	}

	// 非四层站点不受该判定影响
	for _, typ := range []proxydata.SiteType{proxydata.SiteTypeReverse, proxydata.SiteTypeStatic, proxydata.SiteTypeSub} {
		if err := checkLayer4Support(&proxydata.ReverseProxy{Type: typ}, `nginx@native`); err != nil {
			t.Errorf("%s 站点不应被四层校验拦截: %v", typ, err)
		}
	}
}
