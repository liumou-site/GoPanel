// sqlquote.go SQL 标识符与字符串字面量转义助手。
//
// 背景：本地容器模式经 `mysql -e` / `psql -c` 执行拼装的 SQL，
// 库名 / 账号名 / 密码等来自 API 请求，直接插值会导致 SQL 注入
// （如库名 `x`; DROP DATABASE mysql; --`）。
// 远程模式走 database/sql 参数化查询，本文件仅服务拼 SQL 的场景。
package database

import "strings"

// mysqlIdent 转义 MySQL 标识符（反引号加倍后包裹）。
func mysqlIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// pgIdent 转义 PostgreSQL 标识符（双引号加倍后包裹）。
func pgIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// sqlLiteral 转义 SQL 字符串字面量（单引号加倍后包裹）。
// MySQL 与 PostgreSQL 均以单引号界定字符串、以两个单引号表示转义。
func sqlLiteral(value string) string {
	return `'` + strings.ReplaceAll(value, `'`, `''`) + `'`
}
