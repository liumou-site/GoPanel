package operationlog

import "testing"

func TestAtoi(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"   ", 0},
		{"12", 12},
		{" 12 ", 12},
		{"0", 0},
		{"-1", 0}, // 负数按 0 处理
		{"abc", 0},
		{"12abc", 0},
	}
	for _, tc := range cases {
		if got := atoi(tc.in); got != tc.want {
			t.Errorf("atoi(%q) = %d，期望 %d", tc.in, got, tc.want)
		}
	}
}
