package notify

import (
	"strings"
	"testing"
)

func TestValidLevel(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{LevelInfo, true},
		{LevelWarn, true},
		{LevelError, true},
		{"", false},
		{"INFO", false},
		{"fatal", false},
		{" info", false},
	}
	for _, tc := range cases {
		if got := ValidLevel(tc.in); got != tc.want {
			t.Errorf("ValidLevel(%q) = %v，期望 %v", tc.in, got, tc.want)
		}
	}
}

func TestQueryRequestNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   QueryRequest
		want QueryRequest
	}{
		{
			name: "全零值取默认分页与全部筛选",
			in:   QueryRequest{},
			want: QueryRequest{Page: 1, Size: 20, Level: "", Read: ReadFilterAll},
		},
		{
			name: "负数也回退默认",
			in:   QueryRequest{Page: -3, Size: -9, Level: "bad", Read: "unknown"},
			want: QueryRequest{Page: 1, Size: 20, Level: "", Read: ReadFilterAll},
		},
		{
			name: "合法值原样保留",
			in:   QueryRequest{Page: 3, Size: 50, Level: LevelWarn, Read: ReadFilterUnread},
			want: QueryRequest{Page: 3, Size: 50, Level: LevelWarn, Read: ReadFilterUnread},
		},
		{
			name: "超过 100 收敛到 100",
			in:   QueryRequest{Page: 2, Size: 1000, Level: LevelError, Read: ReadFilterRead},
			want: QueryRequest{Page: 2, Size: 100, Level: LevelError, Read: ReadFilterRead},
		},
		{
			name: "非法级别清空但保留已读筛选",
			in:   QueryRequest{Page: 1, Size: 10, Level: "debug", Read: ReadFilterRead},
			want: QueryRequest{Page: 1, Size: 10, Level: "", Read: ReadFilterRead},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.in
			got.Normalize()
			if got != tc.want {
				t.Fatalf("Normalize() = %+v，期望 %+v", got, tc.want)
			}
		})
	}
}

func TestNormalizeIsIdempotent(t *testing.T) {
	q := &QueryRequest{Page: -1, Size: 999, Level: "nope", Read: "nope"}
	q.Normalize()
	first := *q
	q.Normalize()
	if *q != first {
		t.Fatalf("重复 Normalize 结果漂移：%+v -> %+v", first, *q)
	}
}

func TestMessageTableName(t *testing.T) {
	if got := (Message{}).TableName(); strings.Compare(got, "panel_notify_message") != 0 {
		t.Fatalf("TableName() = %q，期望 panel_notify_message", got)
	}
}
