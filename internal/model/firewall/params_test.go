package firewall

import "testing"

func TestNormalizePaging(t *testing.T) {
	cases := []struct {
		name       string
		page, size int
		wantP      int
		wantS      int
	}{
		{"零值取默认", 0, 0, 1, DefaultPageSize},
		{"负页回退", -3, 10, 1, 10},
		{"合法值保留", 4, 50, 4, 50},
		{"超上限收敛", 2, MaxPageSize + 1, 2, MaxPageSize},
		{"负数 size 表示不分页，原样保留", 2, -1, 2, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, s := tc.page, tc.size
			normalizePaging(&p, &s)
			if p != tc.wantP || s != tc.wantS {
				t.Fatalf("normalizePaging = (%d,%d)，期望 (%d,%d)", p, s, tc.wantP, tc.wantS)
			}
		})
	}
}

func TestPageQueryNormalize(t *testing.T) {
	rule := &RulePageQuery{Page: 0, Size: 0, ExcludeDocker: true}
	rule.Normalize()
	if rule.Page != 1 || rule.Size != DefaultPageSize || !rule.ExcludeDocker {
		t.Fatalf("RulePageQuery.Normalize() = %+v", rule)
	}

	fwd := &ForwardPageQuery{Page: -1, Size: 9999}
	fwd.Normalize()
	if fwd.Page != 1 || fwd.Size != MaxPageSize {
		t.Fatalf("ForwardPageQuery.Normalize() = %+v", fwd)
	}
}

func TestNilReceiverNormalizeIsSafe(t *testing.T) {
	var rule *RulePageQuery
	rule.Normalize() // 不应 panic
	var fwd *ForwardPageQuery
	fwd.Normalize()
}
