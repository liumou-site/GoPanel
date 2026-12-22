// rows_value_test.go 远程查询结果单元格转字符串回归（MySQL 文本列返回 []byte）。
package database

import "testing"

func TestQueryCellString(t *testing.T) {
	cases := []struct {
		name string
		in   interface{}
		want string
	}{
		{`nil`, nil, ``},
		{`MySQL 文本列 []byte`, []byte(`appuser`), `appuser`},
		{`字符串`, `appuser`, `appuser`},
		{`数字`, int64(42), `42`},
		{`布尔`, true, `true`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := queryCellString(tc.in); got != tc.want {
				t.Fatalf("queryCellString(%#v) = %q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestUserMetaKey(t *testing.T) {
	if got := userMetaKey(`app`, `%`); got != `app@%` {
		t.Fatalf("userMetaKey = %q", got)
	}
}
