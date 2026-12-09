// 版本替换边界回归（自 store_binary_test.go 拆分，保持测试文件行数受控）。
package service

import (
	"strings"
	"testing"
)

func TestReplaceStoreVersionCoreBoundaries(t *testing.T) {
	cases := []struct{ value, spec, tag, want string }{
		{`https://r/v1.2.3/app`, `1.2`, `v1.3`, `https://r/v1.2.3/app`}, // 1.2 是 1.2.3 的前缀，不误改
		{`https://r/11.2/app`, `1.2`, `v1.3`, `https://r/11.2/app`},     // 前面是数字，不误改
		{`https://r/1.20/app`, `1.2`, `v1.3`, `https://r/1.20/app`},     // 后面是数字，不误改
		{`https://r/v1.2/app`, `1.2`, `v1.3`, `https://r/v1.3/app`},     // 前面 v 前缀允许
		{`app_1.2_linux.tar.gz`, `1.2`, `1.3`, `app_1.3_linux.tar.gz`},  // 分隔符边界允许
	}
	for _, tc := range cases {
		if got := storeBinaryResolveVersion(tc.value, tc.spec, tc.tag); strings.Compare(got, tc.want) != 0 {
			t.Errorf("边界替换 %q: got=%q want=%q", tc.value, got, tc.want)
		}
	}
}
