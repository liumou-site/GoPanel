// format.go .env 单行的拆分与引号处理（值一律明文，含特殊字符时加双引号）。
package envfile

import "strings"

// splitLine 拆分 KEY=VALUE 行；兼容 `export KEY=VALUE`，无 "=" 时整行视为键、值为空。
func splitLine(line string) (string, string) {
	normalized := strings.TrimPrefix(line, `export `)
	idx := strings.Index(normalized, `=`)
	if idx < 0 {
		return strings.TrimSpace(normalized), ``
	}
	key := strings.TrimSpace(normalized[:idx])
	value := Unquote(strings.TrimSpace(normalized[idx+1:]))
	return key, value
}

// Format 渲染单条 KEY=VALUE（需要时加双引号）。
func Format(key, value string) string {
	return key + `=` + Quote(value)
}

// Quote 按 dotenv 习惯给值加引号（含空格 / # / 引号 / 换行时）。
func Quote(value string) string {
	if strings.Compare(value, ``) == 0 {
		return ``
	}
	if !strings.ContainsAny(value, " \t\n\r\"'#$`\\") {
		return value
	}
	// docker compose 读取双引号值时会把 $VAR / ${VAR} 当作插值；用 \$ 转义
	// 既是 compose 认可的写法，也兼容 systemd EnvironmentFile（二进制应用），
	// 避免 "p@ss$word" 被 compose 插值成 "p@ss" 导致面板与容器取值不一致。
	replaced := strings.NewReplacer(
		"\\", "\\\\",
		"\"", "\\\"",
		"\n", "\\n",
		"\r", "\\r",
		"$", "\\$",
	)
	return `"` + replaced.Replace(value) + `"`
}

// Unquote 去掉值的包裹引号（与 Quote 对应）。
func Unquote(value string) string {
	if len(value) < 2 {
		return value
	}
	first, last := value[0], value[len(value)-1]
	if first != last || (first != '"' && first != '\'') {
		return value
	}
	inner := value[1 : len(value)-1]
	if first == '\'' {
		return inner
	}
	// 与 Quote 对应：还原转义字符，并把 compose 字面量写法 $$ / \$ 还原为 $。
	replaced := strings.NewReplacer(
		"\\n", "\n",
		"\\r", "\r",
		"\\\"", "\"",
		"\\\\", "\\",
		"$$", "$",
		"\\$", "$",
	)
	return replaced.Replace(inner)
}

// trimBlankEnds 去掉首尾多余空行并保证以单个换行结尾。
func trimBlankEnds(lines []string) string {
	start := 0
	for start < len(lines) && strings.Compare(strings.TrimSpace(lines[start]), ``) == 0 {
		start++
	}
	end := len(lines)
	for end > start && strings.Compare(strings.TrimSpace(lines[end-1]), ``) == 0 {
		end--
	}
	if start >= end {
		return ``
	}
	return strings.Join(lines[start:end], "\n") + "\n"
}
