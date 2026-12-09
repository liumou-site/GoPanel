// query_tab.go 容器批处理输出解析。
//
// 本地容器模式没有 SQL 连接句柄，只能让容器内的 mysql / psql 以「一条记录一行、
// 字段用制表符分隔」的批处理模式输出，再在这里还原成单元格矩阵——与远程模式
// 的 QueryRows 返回同一种结构，调用方无需关心实例来源。
package database

import "strings"

// parseTabRows 解析制表符分隔的批处理输出。
//
// 空行丢弃、行尾 \r 去掉；mysql -B 会把字段内的制表符转义成 \t，
// 因此按真实制表符切分是安全的（只读监控与库名查询不涉及引号转义）。
func parseTabRows(out string) [][]string {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	rows := make([][]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if strings.Compare(line, ``) == 0 {
			continue
		}
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

// stripClientNotice 去掉 psql 客户端混入输出流的提示行。
//
// docker exec 会把 stdout 与 stderr 合并返回，NOTICE / WARNING 等提示行
// 会混进结果集；这些行不属于任何一条记录，必须在解析前剔除。
func stripClientNotice(out string) string {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	keep := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, `NOTICE:`),
			strings.HasPrefix(trimmed, `WARNING:`),
			strings.HasPrefix(trimmed, `ERROR:`),
			strings.HasPrefix(trimmed, `psql:`):
			continue
		}
		keep = append(keep, line)
	}
	return strings.Join(keep, "\n")
}
