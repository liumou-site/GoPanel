package githubsite

import (
	"strings"
	"testing"
)

func TestSiteApplyDefaults(t *testing.T) {
	empty := &Site{}
	empty.ApplyDefaults()
	if strings.Compare(empty.Online, OnlineUnknown) != 0 {
		t.Fatalf(`空在线状态应回填为 %q，实际 %q`, OnlineUnknown, empty.Online)
	}

	known := &Site{Online: OnlineOn}
	known.ApplyDefaults()
	if strings.Compare(known.Online, OnlineOn) != 0 {
		t.Fatalf(`已有在线状态不应被覆盖: %q`, known.Online)
	}
}

func TestSiteInCooldown(t *testing.T) {
	tests := []struct {
		name          string
		cooldownUntil uint
		now           uint
		want          bool
	}{
		{name: `未设置冷却`, cooldownUntil: 0, now: 100, want: false},
		{name: `冷却尚未到期`, cooldownUntil: 200, now: 100, want: true},
		{name: `冷却恰好到期`, cooldownUntil: 100, now: 100, want: false},
		{name: `冷却已经过期`, cooldownUntil: 50, now: 100, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			site := &Site{CooldownUntil: tt.cooldownUntil}
			if got := site.InCooldown(tt.now); got != tt.want {
				t.Fatalf(`InCooldown(%d)=%v，期望 %v`, tt.now, got, tt.want)
			}
		})
	}
}

func TestSiteAvailable(t *testing.T) {
	tests := []struct {
		name string
		site Site
		now  uint
		want bool
	}{
		{name: `启用且无冷却`, site: Site{Enabled: true}, now: 100, want: true},
		{name: `停用`, site: Site{Enabled: false}, now: 100, want: false},
		{name: `启用但冷却中`, site: Site{Enabled: true, CooldownUntil: 101}, now: 100, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.site.Available(tt.now); got != tt.want {
				t.Fatalf(`Available(%d)=%v，期望 %v`, tt.now, got, tt.want)
			}
		})
	}
}

func TestSiteTableName(t *testing.T) {
	if got := (Site{}).TableName(); strings.Compare(got, `github_accel_site`) != 0 {
		t.Fatalf(`表名错误: %q`, got)
	}
}
