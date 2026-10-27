// redact.go 日志行脱敏：凭据类字段在出网前替换为 ***。
//
// 日志里出现凭据是常态而不是事故——请求头、表单值、API Key 走查都往日志里写。
// 但导出包是要发给别人的（贴工单、进聊天窗口），所以默认「宁可遮错，不可漏」：
// 只对已知的凭据键与协议前缀动手，绝不改写 message 的其余内容。
//
// Go 的 regexp 是 RE2，没有反向引用与前瞻，所以键名的引号形态只能用
// 「分别出一条规则」的方式覆盖：JSON 带引号、日志键值不带引号。
package logexport

import "regexp"

// 键名分组（JSON 形态与裸键值形态各一条）。
const (
	// sensitiveKeys 需要整段遮蔽的键（值一律替换为 ***）。
	// authorization 只遮凭据部分（保留 Bearer / Basic 前缀，便于判断用的是哪种凭据），
	// 所以它不在这一组里，由 authPattern 单独处理。
	sensitiveKeys = `password|passwd|pwd|secret|token|private[_-]?key|access[_-]?key|credential|x-api-key|api[_-]?key|cookie|set-cookie`
	// 引号形态：`"key":"value"` / `"key": "value"`
	quotedPattern = `(?i)"(` + sensitiveKeys + `)"\s*:\s*("(?:[^"\\]|\\.)*"|[^,}\s]*)`
	// 裸键形态：`key=value` / `key: value`（query、表单、非 JSON 行）
	barePattern = `(?i)(?:^|[\s&?,;{])(` + sensitiveKeys + `)\s*[:=]\s*("[^"]*"|[^\s&,;}]+)`
	// Authorization：JSON 与请求头两种写法共用一个模式，只遮凭据本身
	authPattern = `(?i)((?:^|[\s{,"])authorization"?(?:\s*[:=]\s*"))(bearer|basic|token)\s+[^"\s,}]+`
)

var (
	reQuoted = regexp.MustCompile(quotedPattern)
	reBare   = regexp.MustCompile(barePattern)
	reAuth   = regexp.MustCompile(authPattern)
)

// redactLine 对单行做脱敏（行尾换行符原样保留）。
func redactLine(line string) string {
	line = reAuth.ReplaceAllString(line, `${1}${2} ***`)
	line = reQuoted.ReplaceAllString(line, `"${1}":"***"`)
	line = reBare.ReplaceAllString(line, ` ${1}=***`)
	return line
}
