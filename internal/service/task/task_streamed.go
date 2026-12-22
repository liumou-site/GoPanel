// task_streamed.go 任务内的流式命令执行：输出边产生边回显（区别于 Exec 跑完一次性回显）。
//
// 适用场景：apt / docker 这类耗时久、输出多的命令，逐行回显才能让前端任务弹窗实时推进。
// 原 servicemgr.runStreamed 与 desktop.streamExec 逻辑完全一致，这里统一为一份实现：
// 包级 RunStreamed 接收最小日志接口（便于业务域单测注入），Runner 方法只是薄包装。
package task

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// streamErrorTailLines 失败错误信息里保留的输出尾部行数（完整输出已写任务日志）。
const streamErrorTailLines = 20

// StreamLogger 流式执行所需的最小日志接口（*Runner 天然满足，便于单测注入）。
type StreamLogger interface {
	Logf(format string, args ...any)
	Command(command string)
}

// RunStreamed 流式执行一条命令，把合并输出逐行写入日志（统一实现）。
//
// argv 为完整命令行（argv[0] 为程序名）；env 为空则沿用进程当前环境。
// 记录与日志顺序固定：`$ 完整命令` → `▶ 执行：完整命令` → 逐行输出；
// 非零退出返回 `命令 <cmd> 执行失败: <err>`，日志与错误文案与 servicemgr
// 历史行为保持一致（命令行按空格拼接，面向内置命令无需 shell 转义）。
func RunStreamed(ctx context.Context, log StreamLogger, argv []string, env []string) error {
	if len(argv) == 0 {
		return fmt.Errorf(`命令为空`)
	}
	cmdline := strings.Join(argv, ` `)
	log.Command(cmdline)
	log.Logf(`▶ 执行：%s`, cmdline)
	// #nosec G204 -- argv 来自各业务包内置命令构造（非用户输入）
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if len(env) > 0 {
		cmd.Env = append(cmd.Environ(), env...)
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return err
	}
	_ = pw.Close() // 写端由子进程持有，父进程读端扫完即收
	scanner := bufio.NewScanner(pr)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	tail := make([]string, 0, streamErrorTailLines)
	for scanner.Scan() {
		line := scanner.Text()
		log.Logf(`%s`, line)
		if trimmed := strings.TrimSpace(line); strings.Compare(trimmed, ``) != 0 {
			tail = append(tail, trimmed)
			if len(tail) > streamErrorTailLines {
				tail = tail[len(tail)-streamErrorTailLines:]
			}
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	_ = pr.Close()
	if waitErr != nil {
		// 完整命令与输出尾部随错误回传：任务失败的结论里就能看到是哪条命令、
		// 因为什么实际原因挂了，而不是只有 exit status N。
		return gcsexec.ErrorWithOutput(fmt.Errorf(`命令 %s 执行失败: %w`, cmdline, waitErr),
			strings.Join(tail, "\n"))
	}
	return scanErr
}

// RunStreamed 在任务内流式执行一条命令（委托包级统一实现，与 r.Exec 风格一致）。
func (r *Runner) RunStreamed(ctx context.Context, argv []string, env []string) error {
	return RunStreamed(ctx, r, argv, env)
}
