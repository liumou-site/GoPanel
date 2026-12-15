package upgrade

import (
	"strings"
	"testing"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
)

func TestUpgradeAutoSettingsDefaults(t *testing.T) {
	ResetUpgradeAutoSettingsCacheForTest()
	t.Cleanup(ResetUpgradeAutoSettingsCacheForTest)

	cfg := UpgradeAutoSettingsGet()
	if cfg == nil {
		t.Fatal(`默认配置不应为 nil`)
	}
	if cfg.Enabled {
		t.Error(`默认不应启用闲时自动更新`)
	}
	if strings.Compare(cfg.WindowStart, upgradedata.DefaultUpgradeAutoWindowStart) != 0 {
		t.Errorf(`默认窗口起点 = %q, want %q`, cfg.WindowStart, upgradedata.DefaultUpgradeAutoWindowStart)
	}
	if strings.Compare(cfg.WindowEnd, upgradedata.DefaultUpgradeAutoWindowEnd) != 0 {
		t.Errorf(`默认窗口终点 = %q, want %q`, cfg.WindowEnd, upgradedata.DefaultUpgradeAutoWindowEnd)
	}
}

func TestUpgradeAutoSettingsSaveNormalizes(t *testing.T) {
	ResetUpgradeAutoSettingsCacheForTest()
	t.Cleanup(ResetUpgradeAutoSettingsCacheForTest)

	// KV 在单测环境可能不可用，service 仍会刷新内存缓存；这里只验证归一化与热更新
	saved, _ := UpgradeAutoSettingsSave(&upgradedata.SaveUpgradeAutoSettingsRequest{
		Enabled:     true,
		WindowStart: ` 22:00 `,
		WindowEnd:   `06:00`,
	})
	if saved == nil {
		t.Fatal(`保存应返回配置视图`)
	}
	if !saved.Enabled {
		t.Errorf(`启用开关未生效: %+v`, saved)
	}
	if strings.Compare(saved.WindowStart, `22:00`) != 0 || strings.Compare(saved.WindowEnd, `06:00`) != 0 {
		t.Errorf(`跨午夜窗口未生效: %+v`, saved)
	}

	cached := UpgradeAutoSettingsGet()
	if !cached.Enabled || strings.Compare(cached.WindowStart, `22:00`) != 0 || strings.Compare(cached.WindowEnd, `06:00`) != 0 {
		t.Errorf(`缓存未热更新: %+v`, cached)
	}

	// 非法窗口回退默认值（旧前端 / 脏数据兼容）
	bad, _ := UpgradeAutoSettingsSave(&upgradedata.SaveUpgradeAutoSettingsRequest{
		Enabled:     false,
		WindowStart: `7:30`,
		WindowEnd:   `25:00`,
	})
	if bad == nil {
		t.Fatal(`保存应返回配置视图`)
	}
	if strings.Compare(bad.WindowStart, upgradedata.DefaultUpgradeAutoWindowStart) != 0 {
		t.Errorf(`非法起点应回退默认 %q，实际 %q`, upgradedata.DefaultUpgradeAutoWindowStart, bad.WindowStart)
	}
	if strings.Compare(bad.WindowEnd, upgradedata.DefaultUpgradeAutoWindowEnd) != 0 {
		t.Errorf(`非法终点应回退默认 %q，实际 %q`, upgradedata.DefaultUpgradeAutoWindowEnd, bad.WindowEnd)
	}
}

func TestNormalizeUpgradeAutoWindow(t *testing.T) {
	cases := []struct {
		value string
		want  string
	}{
		{`00:00`, `00:00`},
		{`23:59`, `23:59`},
		{` 08:30 `, `08:30`},
		{``, `00:00`},
		{`7:30`, `00:00`},
		{`24:00`, `00:00`},
		{`12:60`, `00:00`},
		{`ab:cd`, `00:00`},
		{`0800`, `00:00`},
	}
	for _, tc := range cases {
		got, _ := upgradedata.NormalizeUpgradeAutoWindow(tc.value, tc.value)
		if strings.Compare(got, tc.want) != 0 {
			t.Errorf(`NormalizeUpgradeAutoWindow(%q) = %q, want %q`, tc.value, got, tc.want)
		}
	}
}
