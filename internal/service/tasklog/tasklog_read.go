// tasklog_read.go 任务日志文件的读取（含「覆盖行」协议折叠）。
//
// 读取端要把追加式文件还原成「人看到的日志」：镜像分层进度这类高频事件
// 在写入端是追加的覆盖行（\x1e<marker>\x1f<内容>，见 service/task 的
// task_logtail.go），这里按 marker 只保留最后一次出现，并剥离前缀。
// marker 相同的行会夹进不同位置，所以折叠不能在流式扫描里边读边删 ——
// 目标行可能早已写出。做法：全量扫描、按出现顺序记录，最后按「首次出现位置」
// 重排（同一 marker 的行显示在它初次出现的位置上，观感与原地刷新一致）。
package tasklog

import (
	"os"
	"strings"
	"unicode/utf8"
)

// replaceMarkerPrefix 覆盖行前缀（与 service/task 的写入端约定一致）
const replaceMarkerPrefix = "\x1e"

// replaceMarkerSep 覆盖行内 marker 与内容的分隔符
const replaceMarkerSep = "\x1f"

// ReadRendered 读取任务日志并折叠覆盖行（前端展示用）。
// 首尾按展示口径处理：丢弃末尾换行与被字节截断的多字节残片。
// 文件不存在返回空串。
func ReadRendered(id, typ string, limit int) string {
	raw := Read(id, typ, limit)
	if strings.Compare(raw, ``) == 0 {
		return ``
	}
	// 截断发生在行首时可能切出半个多字节字符，先丢掉残片再折叠
	return foldCoverLines(strings.TrimRight(trimToValidUTF8(raw), "\n"))
}

// ReadFull 读取任务日志并折叠覆盖行（与 ReadRendered 同义，语义更直白）。
// 仍受 readLimitBytes 上限约束 —— 「全文」不等于「无上限」。
func ReadFull(id, typ string) string {
	return ReadRendered(id, typ, 0)
}

// foldCoverLines 折叠覆盖行：同一 marker 只保留最后一次，位置取首次出现处。
func foldCoverLines(raw string) string {
	if strings.Compare(raw, ``) == 0 || !strings.Contains(raw, replaceMarkerPrefix) {
		return raw
	}
	lines := strings.Split(raw, "\n")
	type slot struct {
		// order 该 marker 首次出现的位置（用于还原显示次序）
		order int
		// content 最后一次出现的行内容（已剥离前缀）
		content string
	}
	var (
		out   []string // 普通行（含占位）
		slots = map[string]*slot{}
	)
	for _, line := range lines {
		if !strings.HasPrefix(line, replaceMarkerPrefix) {
			out = append(out, line)
			continue
		}
		body := line[len(replaceMarkerPrefix):]
		marker, content, found := strings.Cut(body, replaceMarkerSep)
		if !found {
			// 前缀存在但没有分隔符：不是覆盖行，原样保留（容错，不吞内容）
			out = append(out, line)
			continue
		}
		if s, ok := slots[marker]; ok {
			s.content = content
			continue
		}
		slots[marker] = &slot{order: len(out), content: content}
		out = append(out, ``) // 占位，稍后按 order 填回
	}
	if len(slots) == 0 {
		return raw
	}
	for _, s := range slots {
		if s.order < len(out) {
			out[s.order] = s.content
		}
	}
	// 末尾的读取截断可能切掉换行，保持与原始文件一致
	return strings.Join(out, "\n")
}

// Exists 任务日志文件是否存在（接口侧判断「有无日志可看」）
func Exists(id, typ string) bool {
	info, err := os.Stat(Path(id, typ))
	return err == nil && info != nil && !info.IsDir()
}

// trimToValidUTF8 丢弃被字节截断的多字节字符残片（按字节 seek 读取后调用）
func trimToValidUTF8(s string) string {
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r != utf8.RuneError || size > 1 {
			return s
		}
		s = s[1:]
	}
	return s
}
