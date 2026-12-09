// util.go 路由管理域的小工具（数字转换等）。
package route

import (
	"strconv"
	"strings"
)

// itoa 整数转字符串（避免 `strconv` 在各调用点重复 import）。
func itoa(v int) string { return strconv.Itoa(v) }

// parseHexUint 解析十六进制无符号整数（内核能力位图 / 权限掩码）。
func parseHexUint(s string) (uint64, error) {
	s = trimHexPrefix(s)
	return strconv.ParseUint(s, 16, 64)
}

// trimHexPrefix 去掉 0x / 0X 前缀。
func trimHexPrefix(s string) string {
	if len(s) > 2 && (strings.Compare(s[:2], `0x`) == 0 || strings.Compare(s[:2], `0X`) == 0) {
		return s[2:]
	}
	return s
}
