// acme_account_test.go ACME 签发前「DNS 账号可用性」前置校验的单测。
//
// 为什么值得单测：账号不存在 / 已停用这两种情况过去要等整个 DNS-01 任务跑完
// （可达数分钟）才以「失败」呈现，还白耗一次 CA 速率配额。现在提前拦下，
// 码与文案要能被钉住，否则哪天有人把校验挪走也没人发现。
package ssl

import (
	"errors"
	"strings"
	"testing"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// withDNSAccountLoader 临时替换账号加载器（测试结束还原，不影响其它用例）。
func withDNSAccountLoader(t *testing.T, fn func(string) (*dnsaccountdata.Account, error)) {
	t.Helper()
	old := dnsAccountLoader
	dnsAccountLoader = fn
	t.Cleanup(func() { dnsAccountLoader = old })
}

// TestCheckDNSAccountEmpty 未选账号时给出专用码，文案指明去哪儿选。
func TestCheckDNSAccountEmpty(t *testing.T) {
	err := checkDNSAccount(``)
	if got := berrors.CodeOf(err); strings.Compare(string(got), string(berrors.CodeCertDNSAccountRequired)) != 0 {
		t.Fatalf(`错误码 = %q`, got)
	}
	if !strings.Contains(err.Error(), `DNS 账号`) {
		t.Fatalf(`文案应指明缺什么: %s`, err.Error())
	}
}

// TestCheckDNSAccountNotFound 账号被删（或 uuid 过期）时提示刷新重选。
func TestCheckDNSAccountNotFound(t *testing.T) {
	withDNSAccountLoader(t, func(string) (*dnsaccountdata.Account, error) {
		return nil, errors.New(`DNS 账号不存在`)
	})
	err := checkDNSAccount(`0192d3e4-0000-7000-8000-000000000001`)
	if got := berrors.CodeOf(err); strings.Compare(string(got), string(berrors.CodeCertDNSAccountNotFound)) != 0 {
		t.Fatalf(`错误码 = %q`, got)
	}
	if !strings.Contains(err.Error(), `重新选择`) {
		t.Fatalf(`文案应给出下一步: %s`, err.Error())
	}
}

// TestCheckDNSAccountNilLoader 加载器未装配时不拦：不因为「查不到」而误伤。
func TestCheckDNSAccountNilLoader(t *testing.T) {
	withDNSAccountLoader(t, nil)
	if err := checkDNSAccount(`some-uuid`); err != nil {
		t.Fatalf(`未装配加载器时不应拦截: %v`, err)
	}
}

// TestCheckDNSAccountDisabled 停用账号要点名账号并指向「启用」。
func TestCheckDNSAccountDisabled(t *testing.T) {
	withDNSAccountLoader(t, func(string) (*dnsaccountdata.Account, error) {
		return &dnsaccountdata.Account{Name: `aliyun-main`, Enabled: `off`}, nil
	})
	err := checkDNSAccount(`some-uuid`)
	if got := berrors.CodeOf(err); strings.Compare(string(got), string(berrors.CodeCertDNSAccountDisabled)) != 0 {
		t.Fatalf(`错误码 = %q`, got)
	}
	if !strings.Contains(err.Error(), `aliyun-main`) || !strings.Contains(err.Error(), `启用`) {
		t.Fatalf(`文案应点名账号并指向启用: %s`, err.Error())
	}
}

// TestCheckDNSAccountEnabled 正常账号放行。
func TestCheckDNSAccountEnabled(t *testing.T) {
	withDNSAccountLoader(t, func(string) (*dnsaccountdata.Account, error) {
		return &dnsaccountdata.Account{Name: `cloudflare`, Enabled: `on`}, nil
	})
	if err := checkDNSAccount(`some-uuid`); err != nil {
		t.Fatalf(`已启用账号不应被拦截: %v`, err)
	}
}
