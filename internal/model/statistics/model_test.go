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
		if got := NormalizeAppIdent(tc.in); got != tc.want {
			t.Errorf("NormalizeAppIdent(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeAppIdentIsStable(t *testing.T) {
	want := NormalizeAppIdent("  Mixed-Case.App ")
	if got := NormalizeAppIdent(want); got != want {
		t.Fatalf("重复归一化应稳定：%q -> %q", want, got)
	}
}

func TestNoticeTableName(t *testing.T) {
	if got := (Notice{}).TableName(); got != "stat_notice" {
		t.Fatalf("Notice.TableName = %q", got)
	}
}

func TestAppIdentComparisonIsCaseInsensitive(t *testing.T) {
	// 两个仅大小写不同的标识，经归一化后应能相等比较（商店页/统计端共用口径）
	if NormalizeAppIdent("Nginx") != NormalizeAppIdent(strings.ToUpper("nginx")) {
		t.Fatal("归一化后大小写不同的同一标识应相等")
	}
}
