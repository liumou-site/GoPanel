package operationlog

import (
	"strings"
	"testing"
)

func TestListParamsNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   ListParams
		want ListParams
	}{
		{
			name: "零值取默认分页",
			in:   ListParams{},
			want: ListParams{Page: 1, Size: DefaultPageSize},
		},
		{
			name: "负数回退默认",
			in:   ListParams{Page: -5, Size: -1},
			want: ListParams{Page: 1, Size: DefaultPageSize},
		},
		{
			name: "合法值原样保留",
			in:   ListParams{Page: 4, Size: 50},
			want: ListParams{Page: 4, Size: 50},
		},
		{
			name: "超过上限收敛",
			in:   ListParams{Page: 2, Size: MaxPageSize + 500},
			want: ListParams{Page: 2, Size: MaxPageSize},
		},
		{
			name: "恰好等于上限不截断",
			in:   ListParams{Page: 1, Size: MaxPageSize},
			want: ListParams{Page: 1, Size: MaxPageSize},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 保留其它字段，确认 Normalize 只动分页两项
			in := tc.in
			in.Action = "login"
			got := in
			got.Normalize()
			if got.Page != tc.want.Page || got.Size != tc.want.Size {
				t.Fatalf("分页 = (%d,%d)，期望 (%d,%d)", got.Page, got.Size, tc.want.Page, tc.want.Size)
			}
			if strings.Compare(got.Action, "login") != 0 {
				t.Fatalf("Normalize 误改了非分页字段 Action = %q", got.Action)
			}
		})
	}
}

func TestNormalizeIsIdempotent(t *testing.T) {
	p := &ListParams{Page: 0, Size: MaxPageSize * 2}
	p.Normalize()
	first := *p
	p.Normalize()
	if *p != first {
		t.Fatalf("重复 Normalize 结果漂移：%+v -> %+v", first, *p)
	}
}
