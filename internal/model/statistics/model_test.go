package statistics

import (
	"strings"
	"testing"
)

func TestNormalizeAppIdent(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  Nginx  ", "nginx"},
		{"My-App", "my-app"},
		{"", ""},
		{"   ", ""},
		{"ALREADY_LOWER", "already_lower"},
	}
	for _, tc := range cases {
		if got := NormalizeAppIdent(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Errorf("NormalizeAppIdent(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeAppIdentIsStable(t *testing.T) {
	want := NormalizeAppIdent("  Mixed-Case.App ")
	if got := NormalizeAppIdent(want); strings.Compare(got, want) != 0 {
		t.Fatalf("重复归一化应稳定：%q -> %q", want, got)
	}
}

func TestNoticeTableName(t *testing.T) {
	if got := (Notice{}).TableName(); strings.Compare(got, "stat_notice") != 0 {
		t.Fatalf("Notice.TableName = %q", got)
	}
}

func TestAppIdentComparisonIsCaseInsensitive(t *testing.T) {
	// 两个仅大小写不同的标识，经归一化后应能相等比较（商店页/统计端共用口径）
	if strings.Compare(NormalizeAppIdent("Nginx"), NormalizeAppIdent(strings.ToUpper("nginx"))) != 0 {
		t.Fatal("归一化后大小写不同的同一标识应相等")
	}
}
