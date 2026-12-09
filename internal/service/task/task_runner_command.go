// task_runner_command.go 任务执行器记录「这条任务到底跑了什么命令」。
//
// 为什么必须记：任务失败时日志里只有引擎/命令的输出（invalid reference format、
// exit status 1 …），用户与运维拿不到任何可复现的输入 —— 到底拉的是哪个引用、
// 经没经镜像站、执行的完整命令行长什么样，全靠猜。
//
// 三条约束：
//  1. 命令行是**原文**，调用方给什么记什么（不重排、不省略参数）；
//  2. 落到任务行（Commands 字段，每行一条）并进日志文件，历史记录与实时日志
//     都能看到；任务行的同一命令行只记一次，反复重试不刷屏；
//  3. 记命令绝不阻断任务：字段超长时截断并标注，写日志失败已由 writeLog 兜底。
package task

import (
	"strings"
)

const (
	// commandsKeepLines 任务行保留的命令条数上限（超出只留最近的）
	commandsKeepLines = 100
	// commandsKeepBytes 任务行命令文本的字节上限（防单条超长撑爆 TEXT 行）
	commandsKeepBytes = 32 << 10
	// commandLogMaxLen 写进日志文件时单条命令行的截断上限
	commandLogMaxLen = 2000
)

// Command 记录一条已执行的完整命令（去重 + 落库 + 写日志）。
// 同一任务内重复执行同一条命令（重试、循环里的同一步骤）只记第一次。
func (r *Runner) Command(command string) {
	cmd := strings.TrimSpace(command)
	if strings.Compare(cmd, ``) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.appendCommandLocked(cmd)
}

// Commands 已记录的命令行列表（按执行顺序）
func (r *Runner) Commands() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.Compare(r.data.Commands, ``) == 0 {
		return nil
	}
	return strings.Split(r.data.Commands, "\n")
}

// appendCommandLocked 追加命令行（调用方持锁）
func (r *Runner) appendCommandLocked(cmd string) {
	lines := r.commandLinesLocked()
	for _, line := range lines {
		if strings.Compare(line, cmd) == 0 {
			return // 同一任务内同一条命令只记一次
		}
	}
	lines = append(lines, cmd)
	r.data.Commands = joinCommands(lines)
	line := cmd
	if len(line) > commandLogMaxLen {
		line = line[:commandLogMaxLen] + `…（命令过长，已截断）`
	}
	r.writeLog(`$ ` + line + "\n")
}

// commandLinesLocked 当前命令行列表（含任务行兜底：尾部片段里也可能有命令）
func (r *Runner) commandLinesLocked() []string {
	if strings.Compare(r.data.Commands, ``) == 0 {
		return nil
	}
	return strings.Split(r.data.Commands, "\n")
}

// joinCommands 命令行列表 → 任务行存储文本（行数 / 字节双上限，留最近的）
func joinCommands(lines []string) string {
	if len(lines) > commandsKeepLines {
		lines = lines[len(lines)-commandsKeepLines:]
	}
	for len(lines) > 1 && commandsBytes(lines) > commandsKeepBytes {
		lines = lines[1:]
	}
	if len(lines) == 1 && commandsBytes(lines) > commandsKeepBytes {
		single := lines[0]
		if len(single) > commandsKeepBytes {
			single = single[:commandsKeepBytes] + `…（已截断）`
		}
		return single
	}
	return strings.Join(lines, "\n")
}

// commandsBytes 命令行列表按 UTF-8 计的总字节数（换行计一字节）
func commandsBytes(lines []string) int {
	n := len(lines) - 1
	for _, line := range lines {
		n += len(line)
	}
	return n
}
