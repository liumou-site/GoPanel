package sysinfo

import "strings"

// 本文件集中放置 sysinfo 内部使用的小型字符串工具，
// 便于单元测试覆盖（避免散落在业务文件中难以验证）。

// splitFields 按空白切分字符串（等价于 strings.Fields，命名更贴合调用场景）
func splitFields(s string) []string {
	return strings.Fields(s)
}

// cut 按分隔符切分（等价于 strings.Cut）
func cut(s, sep string) (before, after string, found bool) {
	return strings.Cut(s, sep)
}

// equalFold 忽略大小写比较
func equalFold(a, b string) bool {
	return strings.EqualFold(a, b)
}

// cutKV 解析「Key: value」形式的一行
func cutKV(line string) (string, string, bool) {
	key, value, ok := cut(line, `:`)
	if !ok {
		return ``, ``, false
	}
	return strings.TrimSpace(key), strings.TrimSpace(value), true
}
