// rows_value.go 数据库查询结果单元格转字符串（远程 SQL 驱动共用）。
package database

import "fmt"

// queryCellString 把 database/sql 扫描到 any 的单元格转为可读字符串。
// MySQL 驱动对文本列（账号名、主机名、库名等）扫描结果是 []byte，
// 若直接 fmt.Sprintf("%v") 会得到 "[97 112 112 118 ...]" 形式的字节数组，
// 导致远程实例的用户列表/同步结果失真、本地账号元数据无法匹配。
func queryCellString(v interface{}) string {
	if v == nil {
		return ``
	}
	if raw, ok := v.([]byte); ok {
		return string(raw)
	}
	return fmt.Sprintf(`%v`, v)
}
