package container

import "testing"

func TestRegistryCheckSettingsNormalize(t *testing.T) {
	tests := []struct {
		in   int
		want int
	}{
		{0, 60},
		{1, 5},
		{5, 5},
		{60, 60},
		{1440, 1440},
		{2000, 1440},
	}
	for _, tt := range tests {
		s := RegistryCheckSettings{IntervalMinutes: tt.in}
		s.Normalize()
		if s.IntervalMinutes != tt.want {
			t.Fatalf(`Normalize(%d) = %d，期望 %d`, tt.in, s.IntervalMinutes, tt.want)
		}
	}
}

func TestRegistryCheckSettingsDefaultDisabled(t *testing.T) {
	ResetRegistryCheckCacheForTest()
	s := RegistryCheckSettingsGet()
	if s.Enabled || s.IntervalMinutes != 60 {
		t.Fatalf(`默认设置应为关闭 / 60 分钟，实际: %+v`, s)
	}
}
