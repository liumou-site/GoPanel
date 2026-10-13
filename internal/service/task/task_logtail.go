// task_logtail.go 任务日志的内存尾部窗口与「覆盖行」协议。
//
// 两个问题放在一起解决：
//
//  1. ReplaceLog（镜像分层进度）要「同一层 ID 反复覆盖同一行」，但日志本体已经
//     是**追加写**的文件，不可能回头改中间某一行。于是约定一个行内协议：
//
//     行以 \x1e 开头 → 「覆盖行」，格式 \x1e<marker>\x1f<内容>
//
//     读取时（见 tasklog 的 reader）同一 marker 只保留最后一次出现的行并剥掉前缀。
//     进程内先尝试内存尾部窗口原地改（覆盖当前页正在看的进度行，
//     前端下一次轮询就能看到变化），窗口内没命中就退回追加一条覆盖行。
//
//  2. 任务行（数据库）仍保留一份**尾部片段**，供任务中心列表之外的历史记录查看：
//     面板重启前的日志文件可能已被轮转删除，任务行里的尾巴是最后的兜底。
//     只存尾部 → 单行 TEXT 的写入量恒定，不会被超大日志撑爆。
package task

import (
	"strings"
)

const (
	// tailKeepLines 内存尾部窗口保留的行数（覆盖行改写与任务行兜底片段共用）
	tailKeepLines = 400
	// tailKeepBytes 内存尾部窗口的字节上限（防单行超长撑爆内存）
	tailKeepBytes = 128 << 10

	// replaceMarkerPrefix 覆盖行前缀（读取端按它识别并剥离）
	replaceMarkerPrefix = "\x1e"
	// replaceMarkerSep 覆盖行内 marker 与内容的分隔符
	replaceMarkerSep = "\x1f"
)

// appendTail 追加一行到尾部窗口，超出容量丢最旧
func appendTail(tail *[]string, line string) []string {
	*tail = append(*tail, line)
	// 行数裁剪
	if len(*tail) > tailKeepLines {
		*tail = (*tail)[len(*tail)-tailKeepLines:]
	}
	// 字节裁剪：极端情况下（单行巨长 / 行数不多但内容大）再砍一刀
	for len(*tail) > 1 && tailBytes(*tail) > tailKeepBytes {
		*tail = (*tail)[1:]
	}
	return *tail
}

// replaceTailLine 在尾部窗口里就地改写包含 marker 的最近一行，返回是否命中
func replaceTailLine(tail *[]string, marker, line string) bool {
	for i := len(*tail) - 1; i >= 0; i-- {
		if strings.Contains((*tail)[i], marker) {
			(*tail)[i] = line
			return true
		}
	}
	return false
}

// joinTail 拼接尾部窗口为文本（任务行的日志兜底片段）
func joinTail(tail []string) string {
	return strings.Join(tail, "\n")
}

// tailBytes 尾部窗口当前字节数（按 UTF-8 计算，避免切断多字节字符时误判）
func tailBytes(tail []string) int {
	n := len(tail) - 1 // 换行符
	for _, line := range tail {
		n += len(line)
	}
	return n
}
