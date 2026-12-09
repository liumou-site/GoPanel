package systemcheck

import (
	"strings"
	"testing"
)

func TestCheckFirewallEnabled(t *testing.T) {
	items := checkFirewall(&FirewallStatus{Backend: `firewalld`, Available: true, Enabled: true, Running: true, Supported: true})
	if len(items) != 1 || strings.Compare(items[0].Level, LevelOK) != 0 {
		t.Fatalf(`防火墙已开启应为 ok，实际 %+v`, items)
	}
}

func TestCheckFirewallDisabled(t *testing.T) {
	items := checkFirewall(&FirewallStatus{Backend: `ufw`, Available: true, Enabled: false})
	if len(items) != 1 || strings.Compare(items[0].Level, LevelWarning) != 0 {
		t.Fatalf(`防火墙未开启应为 warning，实际 %+v`, items)
	}
	if strings.Compare(items[0].Advice, ``) == 0 {
		t.Fatal(`未开启时应给出处理建议`)
	}
}

func TestCheckFirewallNoBackend(t *testing.T) {
	items := checkFirewall(&FirewallStatus{Backend: `none`})
	if len(items) != 1 || strings.Compare(items[0].Level, LevelWarning) != 0 {
		t.Fatalf(`无可用实现应为 warning，实际 %+v`, items)
	}
}

func TestCheckFirewallNilStatus(t *testing.T) {
	items := checkFirewall(nil)
	if len(items) != 1 || strings.Compare(items[0].Level, LevelInfo) != 0 {
		t.Fatalf(`探测失败应降级为 info，实际 %+v`, items)
	}
}
