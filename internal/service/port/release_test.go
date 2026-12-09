package port

// release_test.go 一键放行的分支覆盖：入参校验、防火墙能力探测、幂等查重、
// 规则下发与错误透传。防火墙能力经包级探针替换为内存实现，不发真实命令。

import (
	"errors"
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	"cnb.cool/liumou178/GoPanel/internal/service/firewall"
)

// fakeFirewall 可编程的防火墙能力替身。
type fakeFirewall struct {
	status    *firewalldata.Status // 状态探测结果
	statusErr error                // 状态探测错误
	rules     []*firewalldata.Rule // 查重返回的规则
	listQuer  *firewall.RuleQuery  // 记录查重条件
	listErr   error                // 查重错误
	added     []*firewall.CreateRuleOption
	addErr    error
}

// stubFirewall 用替身替换包级探针，测试结束还原。
func stubFirewall(t *testing.T, fake *fakeFirewall) {
	t.Helper()
	prev := firewallPortProbe
	firewallPortProbe = &portFirewallProbe{
		status: func() (*firewalldata.Status, *firewalldata.Environment, error) {
			return fake.status, &firewalldata.Environment{}, fake.statusErr
		},
		list: func(_ string, q *firewall.RuleQuery) ([]*firewalldata.Rule, error) {
			fake.listQuer = q
			return fake.rules, fake.listErr
		},
		add: func(opt *firewall.CreateRuleOption) error {
			if fake.addErr != nil {
				return fake.addErr
			}
			fake.added = append(fake.added, opt)
			return nil
		},
	}
	t.Cleanup(func() { firewallPortProbe = prev })
}

// enabledStatus 一台启用且可管理的 firewalld。
func enabledStatus() *firewalldata.Status {
	return &firewalldata.Status{Backend: string(firewall.BackendFirewalld), Available: true, Enabled: true, Supported: true}
}

// TestReleaseInvalidInput 端口 / 协议不合法时直接拒绝，不碰防火墙。
func TestReleaseInvalidInput(t *testing.T) {
	fake := &fakeFirewall{status: enabledStatus()}
	stubFirewall(t, fake)
	cases := []struct {
		name     string
		protocol string
		port     int
	}{
		{name: `端口为 0`, protocol: `tcp`, port: 0},
		{name: `端口越界`, protocol: `tcp`, port: 70000},
		{name: `协议不支持`, protocol: `icmp`, port: 80},
	}
	for _, c := range cases {
		if _, err := PortSvc.Release(c.protocol, c.port); !errors.Is(err, ErrPortInvalid) {
			t.Fatalf(`%s：应返回 ErrPortInvalid，实际 %v`, c.name, err)
		}
	}
	if len(fake.added) != 0 || fake.listQuer != nil {
		t.Fatal(`入参不合法时不应查询或下发规则`)
	}
}

// TestReleaseNoFirewall 未检测到防火墙 / 实现不支持规则管理时给出对应错误。
func TestReleaseNoFirewall(t *testing.T) {
	cases := []struct {
		name   string
		status *firewalldata.Status
		want   error
	}{
		{name: `无防火墙`, status: &firewalldata.Status{Backend: string(firewall.BackendNone)}, want: ErrNoFirewall},
		{name: `状态为空`, status: nil, want: ErrNoFirewall},
		{name: `未知实现`, status: &firewalldata.Status{Backend: `unknown-fw`, Available: true, Supported: true}, want: ErrUnsupported},
	}
	for _, c := range cases {
		fake := &fakeFirewall{status: c.status}
		stubFirewall(t, fake)
		if _, err := PortSvc.Release(`tcp`, 8080); !errors.Is(err, c.want) {
			t.Fatalf(`%s：期望 %v，实际 %v`, c.name, c.want, err)
		}
		if len(fake.added) != 0 {
			t.Fatalf(`%s：不应下发规则`, c.name)
		}
	}
}

// TestReleaseAddsRule 未放行时补一条入站 allow 规则，查重条件与列表口径一致。
func TestReleaseAddsRule(t *testing.T) {
	fake := &fakeFirewall{status: enabledStatus()}
	stubFirewall(t, fake)
	result, err := PortSvc.Release(`TCP`, 8080)
	if err != nil {
		t.Fatalf(`放行应成功，实际 %v`, err)
	}
	if result.Existed || strings.Compare(result.Backend, string(firewall.BackendFirewalld)) != 0 || strings.Compare(result.Protocol, `tcp`) != 0 {
		t.Fatalf(`结果不符合预期：%+v`, result)
	}
	if fake.listQuer == nil || strings.Compare(fake.listQuer.Port, `8080`) != 0 || strings.Compare(fake.listQuer.Action, string(firewall.ActionAllow)) != 0 {
		t.Fatalf(`查重条件不正确：%+v`, fake.listQuer)
	}
	if len(fake.added) != 1 {
		t.Fatalf(`应下发 1 条规则，实际 %d`, len(fake.added))
	}
	opt := fake.added[0]
	if strings.Compare(opt.Action, string(firewall.ActionAllow)) != 0 || strings.Compare(opt.Direction, string(firewall.DirectionIn)) != 0 ||
		strings.Compare(opt.Protocol, `tcp`) != 0 || strings.Compare(opt.Port, `8080`) != 0 || strings.Compare(opt.Remark, ``) == 0 {
		t.Fatalf(`下发规则不符合预期：%+v`, opt)
	}
	// 默认持久化：重启后规则仍在（面板的一贯行为）
	if !opt.Persist() {
		t.Fatal(`一键放行的规则应默认持久化`)
	}
}

// TestReleaseIdempotent 已有放行规则时幂等返回，不重复下发。
func TestReleaseIdempotent(t *testing.T) {
	fake := &fakeFirewall{
		status: enabledStatus(),
		rules:  []*firewalldata.Rule{{Action: string(firewall.ActionAllow), Protocol: `tcp`, Port: `8080-8090`}},
	}
	stubFirewall(t, fake)
	result, err := PortSvc.Release(`tcp`, 8080)
	if err != nil {
		t.Fatalf(`已放行应正常返回，实际 %v`, err)
	}
	if !result.Existed {
		t.Fatal(`应标记为已存在`)
	}
	if len(fake.added) != 0 {
		t.Fatal(`已放行时不应重复下发规则`)
	}
}

// TestReleaseDenyOnly 只有拒绝规则不算放行，仍需补 allow。
func TestReleaseDenyOnly(t *testing.T) {
	fake := &fakeFirewall{
		status: enabledStatus(),
		rules:  []*firewalldata.Rule{{Action: string(firewall.ActionDeny), Protocol: `tcp`, Port: `22`}},
	}
	stubFirewall(t, fake)
	if _, err := PortSvc.Release(`tcp`, 22); err != nil {
		t.Fatalf(`放行应成功，实际 %v`, err)
	}
	if len(fake.added) != 1 {
		t.Fatalf(`拒绝规则不算放行，应下发 1 条 allow，实际 %d`, len(fake.added))
	}
}

// TestReleaseErrorsPassthrough 探测 / 查重 / 下发失败向上透出，交给 handler 翻译。
func TestReleaseErrorsPassthrough(t *testing.T) {
	boom := errors.New(`boom`)
	cases := []struct {
		name string
		fake *fakeFirewall
	}{
		{name: `状态探测失败`, fake: &fakeFirewall{statusErr: boom}},
		{name: `查重失败`, fake: &fakeFirewall{status: enabledStatus(), listErr: boom}},
		{name: `下发失败`, fake: &fakeFirewall{status: enabledStatus(), addErr: boom}},
	}
	for _, c := range cases {
		stubFirewall(t, c.fake)
		if _, err := PortSvc.Release(`tcp`, 8080); !errors.Is(err, boom) {
			t.Fatalf(`%s：应透出原始错误，实际 %v`, c.name, err)
		}
	}
}

// TestReleaseFirewallDisabled 防火墙未启用仍下发，但提示要在启用后生效。
func TestReleaseFirewallDisabled(t *testing.T) {
	status := enabledStatus()
	status.Enabled = false
	fake := &fakeFirewall{status: status}
	stubFirewall(t, fake)
	result, err := PortSvc.Release(`tcp`, 8080)
	if err != nil {
		t.Fatalf(`放行应成功，实际 %v`, err)
	}
	if len(fake.added) != 1 {
		t.Fatalf(`应下发 1 条规则，实际 %d`, len(fake.added))
	}
	if strings.Compare(result.Message, ``) == 0 || !containsAll(result.Message, `未启用`) {
		t.Fatalf(`提示应说明防火墙未启用：%s`, result.Message)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if strings.Compare(s[i:i+len(sub)], sub) == 0 {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
