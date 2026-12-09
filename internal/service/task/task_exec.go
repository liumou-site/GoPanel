// task_exec.go 任务内的外部命令执行：先记命令、再跑命令、最后如实回显输出。
//
// 与 gcsexec.RunCtx 的关系：执行本身完全复用（同一把串行锁、同一套超时与
// 取消语义），这里只补两件任务中心必须做的事：
//
//  1. 把「完整命令」写进任务记录（见 task_runner_command.go）—— 出了错，
//     用户拿这一行就能自己复现，不必猜面板到底拼了什么；
//  2. 把命令输出逐行写进任务日志 —— 不是跑完才一次性回显，长命令也有进度感。
package task

import (
	"context"
	"fmt"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// Exec 在任务里执行一条系统命令（可取消、带超时）。
//
// 记录与日志顺序固定：`$ 完整命令` → 逐行输出 → （非零退出）`✖ 命令退出码 N`。
// 这样日志里一段输出总能对上它属于哪次执行。调用方拿到 Result 后可自行
// 组织错误文案（不同业务域的失败语义差别很大，这里不改写）。
func (r *Runner) Exec(ctx context.Context, timeout int, name string, args ...string) gcsexec.Result {
	cmdline := CommandLine(name, args...)
	r.Command(cmdline)
	res := gcsexec.RunCtx(ctx, timeout, name, args...)
	for _, line := range splitLines(res.Output) {
		r.Logf(`%s`, line)
	}
	if res.ExitCode != 0 {
		r.Logf(`✖ 命令退出码 %d`, res.ExitCode)
	}
	return res
}

// CommandLine 把「命令 + 参数」渲染成可直接复制到终端执行的命令行。
// 仅对含空白/引号等特殊字符的参数加单引号 —— 纯展示用途，不追求 shell 完备。
func CommandLine(name string, args ...string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteArg(name))
	for _, a := range args {
		parts = append(parts, quoteArg(a))
	}
	return strings.Join(parts, ` `)
}

// quoteArg 需要时给参数加单引号（内部的单引号按 shell 习惯处理）
func quoteArg(s string) string {
	if strings.Compare(s, ``) == 0 {
		return `''`
	}
	if !strings.ContainsAny(s, " \t\n\"'\\$&|;<>()*?[]#~`") {
		return s
	}
	return `'` + strings.ReplaceAll(s, `'`, `'\''`) + `'`
}

// splitLines 命令输出按行切分（去 CRLF、去尾部空白、跳过空行）
func splitLines(out string) []string {
	if strings.Compare(out, ``) == 0 {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimRight(line, " \t"); strings.Compare(line, ``) != 0 {
			result = append(result, line)
		}
	}
	return result
}

// CommandText 组合错误文案时用：`命令 docker compose up -d`。
// 业务域拼错误信息时带上完整命令，用户不看日志也知道是哪条命令挂的。
func CommandText(name string, args ...string) string {
	return fmt.Sprintf(`命令 %s`, CommandLine(name, args...))
}
