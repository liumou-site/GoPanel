package service

import "testing"

func TestStoreVersionNewer(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{`1.2.3`, `1.2.2`, true},             // 常规递增
		{`1.2.3`, `1.2.3`, false},            // 相等
		{`1.2.3`, `1.2.4`, false},            // 更旧
		{`1.10`, `1.9`, true},                // 逐段数值比较
		{`1.9`, `1.10`, false},               // 数值比较不按字典序
		{`2.11.4`, `2.11.3`, true},           // 递增
		{`1.2.3.1`, `1.2.3`, true},           // 多出段 → 新
		{`1.2.3`, `1.2.3.1`, false},          // 段数少 → 不新
		{`v2.11.4`, `2.11.3`, true},          // 剥离 v 前缀
		{`2.11.4`, `v2.11.4`, false},         // 前缀差异不算更新
		{`1.2`, `1.1.9`, true},               // 高位大即新
		{`0.10`, `0.9`, true},                // 零开头数值比较
		{`1.2.4`, `1.2.beta`, true},          // 数字段 vs 字符串段
		{`1.2.3-beta1`, `1.2.3`, true},       // 多出字符串段（宽松语义，见文件头注释）
		{`1.2.3-beta1`, `1.2.3-beta0`, true}, // 后缀数字比较
		{`1.0.0`, `1.0.0-rc1`, false},        // 当前多出段
	}
	for _, c := range cases {
		if got := StoreVersionNewer(c.latest, c.current); got != c.want {
			t.Errorf("StoreVersionNewer(%q, %q) = %v, 期望 %v", c.latest, c.current, got, c.want)
		}
	}
}
