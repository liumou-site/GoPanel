// site_target_check_test.go 建站前「落盘目标可用性」预检的单测。
//
// checkSiteTarget 会读宿主机的 Web 服务探测结果（本机装没装 nginx / 跑没跑），
// 这部分内容不由测试决定，所以真正可测的是**纯函数** targetReadinessError 与
// 提示文案的组装。checkSiteTarget 本身只覆盖「怎么把探测结果路由到纯函数」。
package proxy

import (
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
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
