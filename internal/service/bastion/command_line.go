// command_line.go 从终端输入流里切出「用户到底敲了什么」。
//
// 这里做的是**行编辑模拟**，不是终端仿真：按 \r / \n 定界，处理退格、
// 清行、Ctrl-C/Ctrl-U，过滤 ANSI 转义与方向键。覆盖常规命令行场景
// （含 Tab 补全后的回显内容、上下翻历史的最终行）。
//
// 已知边界（明确不追求）：全屏程序（vim/less/top）内部按键会被当作
// 普通输入累积，因此这类模式下**不落审计**（由全屏模式检测规避误报）；
// PS1 提示符不剥离——提示符文本由 `$ `、`# `、`% ` 结尾启发式裁掉。
package bastion

import (
	"strings"
	"unicode/utf8"
)

// 行编辑控制字符
const (
	ctrlC     = 0x03 // ^C 中断当前行
	ctrlD     = 0x04 // ^D 结束输入
	ctrlL     = 0x0c // ^L 清屏（不影响当前行缓冲）
	ctrlU     = 0x15 // ^U 清空当前行
	ctrlW     = 0x17 // ^W 删除前一个词
	chBackspc = 0x08 // ^H 退格
	chDel     = 0x7f // DEL 退格
	chEsc     = 0x1b // ESC 转义序列起始
	chCR      = '\r' // 回车
	chLF      = '\n' // 换行
	chTab     = '\t' // Tab（终端已展开为补全回显，此处当空白）
)

// commandLineMax 单行缓冲上限（防止粘贴大文本吃内存）
const commandLineMax = 4096

// lineBuffer 命令行缓冲（一次会话一个，不并发）。
type lineBuffer struct {
	buf []rune   // 当前行
	esc int      // 转义序列解析状态：0 普通 / 1 已见 ESC / 2 已见 ESC[ / 3 已见 ESC] (OSC)
	out []string // 已定界的命令行（Feed 归集，Flush 取走）
}

// newLineBuffer 创建行缓冲。
func newLineBuffer() *lineBuffer { return &lineBuffer{buf: make([]rune, 0, 128)} }

// Reset 清空当前行。
func (b *lineBuffer) Reset() { b.buf = b.buf[:0] }

// Feed 喂入一帧输入，归集其中已定界的完整命令行（用 Flush 取走）。
func (b *lineBuffer) Feed(data []byte) {
	b.out = b.out[:0]
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		i += size
		if b.escape(r) {
			continue
		}
		switch r {
		case chCR, chLF:
			b.appendLine(b.take())
		case chBackspc, chDel:
			b.backspace()
		case ctrlU, ctrlC, ctrlD:
			b.Reset()
		case ctrlW:
			b.deleteWord()
		default:
			b.appendChar(r)
		}
	}
}

// Flush 取走本帧归集到的命令行（调用方遍历它做匹配）。
func (b *lineBuffer) Flush() []string { return b.out }

// escape 处理转义序列，返回 true 表示本字符已被消费。
func (b *lineBuffer) escape(r rune) bool {
	switch b.esc {
	case 0:
		if r != chEsc {
			return false
		}
		b.esc = 1
		return true
	case 1:
		b.esc = 0
		switch r {
		case '[':
			b.esc = 2
			return true
		case ']':
			b.esc = 3
			return true
		}
		return true // 其余两字符转义（如 ESC O）整体丢弃
	case 2:
		if r >= 0x40 && r <= 0x7e { // 终止字节
			b.esc = 0
		}
		return true
	case 3:
		if r == 0x07 || r == chEsc { // BEL 或再遇 ESC 结束 OSC
			b.esc = 0
		}
		return true
	}
	b.esc = 0
	return true
}

// appendChar 追加可打印字符。
func (b *lineBuffer) appendChar(r rune) {
	if len(b.buf) >= commandLineMax {
		return
	}
	if r == chTab {
		r = ' '
	}
	if r < 0x20 || r == 0x7f {
		return // 其余控制字符不入行
	}
	b.buf = append(b.buf, r)
}

// backspace 删除最后一个字符。
func (b *lineBuffer) backspace() {
	if n := len(b.buf); n > 0 {
		b.buf = b.buf[:n-1]
	}
}

// deleteWord 删除前一个词（^W）。
func (b *lineBuffer) deleteWord() {
	for len(b.buf) > 0 && b.buf[len(b.buf)-1] == ' ' {
		b.buf = b.buf[:len(b.buf)-1]
	}
	for len(b.buf) > 0 && b.buf[len(b.buf)-1] != ' ' {
		b.buf = b.buf[:len(b.buf)-1]
	}
}

// take 取出当前行并清空。
func (b *lineBuffer) take() string {
	if len(b.buf) == 0 {
		return ``
	}
	line := strings.TrimSpace(string(b.buf))
	b.Reset()
	return trimPrompt(line)
}

// appendLine 归集一条非空命令行（单字符行不算命令，多为误触回车）。
func (b *lineBuffer) appendLine(line string) {
	if strings.Compare(line, ``) == 0 || len(line) < 2 {
		return
	}
	b.out = append(b.out, line)
}

// trimPrompt 裁掉行首的 shell 提示符残留（`user@host:~$ ls` → `ls`）。
//
// 只认 `$ ` / `# ` / `% ` / `> ` 四种结尾，取**最后一个**匹配位置之后的文本；
// 没有匹配则原样返回。这是启发式，宁可少裁也不能把命令本身裁掉。
func trimPrompt(line string) string {
	best := -1
	for _, mark := range []string{`$ `, `# `, `% `, `> `} {
		if idx := strings.LastIndex(line, mark); idx >= 0 && idx+2 > best {
			best = idx + 2
		}
	}
	if best <= 0 || best >= len(line) {
		return line
	}
	return strings.TrimSpace(line[best:])
}
