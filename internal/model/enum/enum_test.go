package enum

import "testing"

// TestSwitch 开关取值：只有 on/off 合法，仅 on 视为开启。
func TestSwitch(t *testing.T) {
	cases := []struct {
		in    Switch
		valid bool
		on    bool
	}{
		{On, true, true},
		{Off, true, false},
		{``, false, false},
		{`yes`, false, false},
		{`ON`, false, false},
	}
	for _, c := range cases {
		if got := c.in.Valid(); got != c.valid {
			t.Errorf("Switch(%q).Valid() = %v，期望 %v", c.in, got, c.valid)
		}
		if got := c.in.IsOn(); got != c.on {
			t.Errorf("Switch(%q).IsOn() = %v，期望 %v", c.in, got, c.on)
		}
	}
}

// TestStatus 启停状态：空值按启用处理（与新建默认值一致）。
func TestStatus(t *testing.T) {
	cases := []struct {
		in      Status
		enabled bool
	}{
		{Enabled, true},
		{``, true},
		{Disabled, false},
		{`paused`, false},
	}
	for _, c := range cases {
		if got := c.in.IsEnabled(); got != c.enabled {
			t.Errorf("Status(%q).IsEnabled() = %v，期望 %v", c.in, got, c.enabled)
		}
	}
}

// TestOnlineAndL4 取值常量与线上存储/接口约定一致。
func TestOnlineAndL4(t *testing.T) {
	if OnlineOn != `on` || OnlineOff != `off` || OnlineUnknown != `unknown` {
		t.Errorf("Online 取值变化: %q/%q/%q", OnlineOn, OnlineOff, OnlineUnknown)
	}
	if TCP != `tcp` || UDP != `udp` || Both != `all` {
		t.Errorf("L4 取值变化: %q/%q/%q", TCP, UDP, Both)
	}
	if Start != `start` || Stop != `stop` {
		t.Errorf("Action 取值变化: %q/%q", Start, Stop)
	}
}
