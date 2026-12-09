package configsync

import (
	"strings"
)

// nginxBlock nginx 配置块（{ } 划分），items 为块内指令，blocks 为嵌套块
type nginxBlock struct {
	name   string        // 块名（如 server / location / upstream）
	args   []string      // 块名后的参数（如 location 的匹配路径）
	items  []string      // 块内指令行
	blocks []*nginxBlock // 嵌套子块
}

// parseNginxBlocks 将 nginx 配置文本解析为块树。
// 已处理：# 行注释、行尾注释、引号包裹的字符串（含分号/大括号）、
// 单行指令；注释中的 { } 不会被计入块计数。
func parseNginxBlocks(content string) []*nginxBlock {
	tokens := nginxTokens(content)
	root := &nginxBlock{name: `root`}
	stack := []*nginxBlock{root}
	var current strings.Builder
	for _, token := range tokens {
		if strings.Compare(token, `{`) != 0 && strings.Compare(token, `}`) != 0 && strings.Compare(token, `;`) != 0 {
			if current.Len() > 0 {
				current.WriteString(` `)
			}
			current.WriteString(token)
			continue
		}
		text := strings.TrimSpace(current.String())
		current.Reset()
		block := stack[len(stack)-1]
		// 空文本仅对指令（;）无意义；{ 与 } 即使前面没有文本也必须处理块结构
		if strings.Compare(text, ``) == 0 && strings.Compare(token, `{`) != 0 && strings.Compare(token, `}`) != 0 {
			continue
		}
		switch token {
		case `{`:
			args := strings.Fields(text)
			if len(args) == 0 {
				continue
			}
			child := &nginxBlock{name: strings.ToLower(args[0]), args: args[1:]}
			block.blocks = append(block.blocks, child)
			stack = append(append([]*nginxBlock{}, stack...), child)
		case `}`:
			if len(stack) > 1 {
				stack = append([]*nginxBlock{}, stack[:len(stack)-1]...)
			}
		default: // ;
			block.items = append(block.items, normalizeNginxDirective(text))
		}
	}
	return root.blocks
}

// nginxTokens 词法拆分：# 注释截断到行尾，引号内的内容保留为单个 token
func nginxTokens(content string) []string {
	tokens := []string{}
	var current strings.Builder
	quote := rune(0)
	special := func(r rune) bool { return r == '{' || r == '}' || r == ';' || r == '\n' || r == '#' }
	emit := func() {
		if current.Len() == 0 {
			return
		}
		tokens = append(tokens, current.String())
		current.Reset()
	}
	for i := 0; i < len(content); i++ {
		r := rune(content[i])
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			current.WriteRune(r)
			continue
		}
		switch {
		case r == '"' || r == '\'':
			quote = r
		case r == '#':
			emit()
			// 跳过注释内容；遇换行符直接补发，避免吞掉行结束符导致后续 token 粘连
			for i < len(content) && content[i] != '\n' {
				i++
			}
			if i < len(content) {
				emit()
				i--
			}
		case special(r):
			emit()
			if r != '\n' {
				tokens = append(tokens, string(r))
			}
		default:
			current.WriteRune(r)
		}
	}
	emit()
	return tokens
}

// normalizeNginxDirective 规整单行指令：合并空白、去掉结尾分号
func normalizeNginxDirective(text string) string {
	fields := strings.Fields(text)
	joined := strings.Join(fields, ` `)
	return strings.TrimSuffix(strings.TrimSpace(joined), `;`)
}
