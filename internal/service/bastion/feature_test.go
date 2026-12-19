// feature_test.go 堡垒机功能总开关的默认关闭、拒绝连接与关闭清理行为。
package bastion

import (
	"errors"
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

func TestBastionFeatureDefaultDisabled(t *testing.T) {
	ConfigureFeature(false, `/etc/gopanel/config.toml`)
	t.Cleanup(func() { ConfigureFeature(true, ``) })

	if FeatureEnabled() {
		t.Fatal(`未注入配置时堡垒机应默认关闭`)
	}
	status := FeatureStatus()
	if status.Enabled || !strings.Contains(status.DisabledReason, `[bastion] enabled`) ||
		!strings.Contains(status.DisabledReason, `宿主机后台终端`) {
		t.Fatalf(`关闭状态提示应说明宿主机终端修改方式: %+v`, status)
	}
	if err := RequireFeatureEnabled(); !errors.Is(err, ErrDisabled) {
		t.Fatalf(`关闭时 RequireFeatureEnabled = %v，期望 ErrDisabled`, err)
	}
	if _, _, err := IssueConnectTicket(`host`, nil, ConnectMeta{}); !errors.Is(err, ErrDisabled) {
		t.Fatalf(`关闭时不应签发令牌，实际 %v`, err)
	}
	if _, err := Dial(&Credentials{AuthType: `password`, Username: `root`, Password: `x`, Host: `127.0.0.1`, Port: 22}); !errors.Is(err, ErrDisabled) {
		t.Fatalf(`关闭时不应发起 SSH 拨号，实际 %v`, err)
	}
	view, err := BastionStatus()
	if err != nil || view.Enabled || view.Total != 0 || strings.Compare(view.ConfigFile, `/etc/gopanel/config.toml`) != 0 {
		t.Fatalf(`关闭时概览只应返回开关状态: %+v err=%v`, view, err)
	}
}

func TestBastionFeatureDisableClosesSessionsAndTickets(t *testing.T) {
	ConfigureFeature(true, `/tmp/gopanel.toml`)
	t.Cleanup(func() { ConfigureFeature(true, ``) })
	onlineSessions.Reset()
	t.Cleanup(func() { onlineSessions.Reset() })

	live := NewLiveSession(`s-disabled`, &SessionOpenInput{HostUuid: `h1`})
	onlineSessions.Add(live)
	if _, _, err := IssueConnectTicket(`h1`, nil, ConnectMeta{}); err != nil {
		t.Fatalf(`开启时应可签发连接票据: %v`, err)
	}
	ConfigureFeature(false, `/tmp/gopanel.toml`)
	select {
	case <-live.Closed():
	default:
		t.Fatal(`关闭功能后在线会话应立即收到关闭信号`)
	}
	if strings.Compare(live.CloseReason(), bastiondata.CloseByAdmin) != 0 {
		t.Fatalf(`在线会话关闭原因应为 admin，实际 %q`, live.CloseReason())
	}
	ticketMu.Lock()
	ticketCount := len(connectTickets)
	ticketMu.Unlock()
	if ticketCount != 0 {
		t.Fatalf(`关闭功能后应作废未使用票据，剩余 %d 条`, ticketCount)
	}
	if FeatureEnabled() {
		t.Fatal(`ConfigureFeature(false) 后应处于关闭状态`)
	}
}
