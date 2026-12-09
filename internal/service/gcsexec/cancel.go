// cancel.go 命令执行的可取消能力：任务被「强制终止」时，正在跑的外部命令
// （docker compose up 拉大镜像、apt 安装……）必须真的被结束，而不是等它
// 自己跑完或撞上超时——否则用户点了终止，界面还在转。
//
// 这里用 go 标准库自己拉起进程（不用 gcs 的 RunTimeout），原因是需要拿到
// process 句柄发信号：
//
//	ctx 取消 → SIGTERM（给 compose 等优雅退出的机会）
//	        → 1 秒内没退出 → SIGKILL（不响应 TERM 的进程兜底）
//
// 输出经管道边读边写缓冲，不会因为只发信号而丢掉已产生的日志。
package gcsexec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const (
	// cancelGracePeriod SIGTERM 后等待进程自行退出的时间
	cancelGracePeriod = time.Second
	// outputLimit 单条命令保留的输出上限（字符），与 gcs 口径一致
	outputLimit = 1 << 20
)

// ErrCanceled 命令因调用方上下文取消而中断
var ErrCanceled = errors.New(`command canceled`)

// runCtx 执行命令并受 ctx 约束（ctx 取消时结束进程）
func runCtx(ctx context.Context, name string, args ...string) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// #nosec G204 -- 参数由本包调用方（RunCtx/RunScriptCtx）构造：命令名与参数是
	// 内置常量或服务端自身拼装（docker compose / 脚本文件路径），不来自用户直接输入；
	// 这里刻意不经 `sh -c` 拼字符串，argv 逐项传入，本身就没有 shell 注入面。
	cmd := exec.Command(name, args...)
	buf := newOutputBuffer(outputLimit)
	cmd.Stdout, cmd.Stderr = buf, buf
	if err := cmd.Start(); err != nil {
		return Result{Output: buf.String(), ExitCode: -1, Err: startError(err)}, nil
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		return buildResult(buf, err), nil
	case <-ctx.Done():
		stopProcess(cmd, done)
		return buildResult(buf, ctx.Err()), ctx.Err()
	}
}

// stopProcess 结束仍在运行的进程：先 SIGTERM，宽限期内没退出再 SIGKILL。
// 进程已退出时 done 会立即返回，不做多余动作。
func stopProcess(cmd *exec.Cmd, done chan error) {
	if cmd.Process == nil {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case err := <-done:
		_ = err
		return
	case <-time.After(cancelGracePeriod):
	}
	_ = cmd.Process.Kill()
	_ = <-done // 进程已收到 SIGKILL，此处错误无需处理
}

// buildResult 组装执行结果：等待错误 → 超时 / 取消 / 退出码，输出取缓冲内容。
func buildResult(buf *outputBuffer, waitErr error) Result {
	out := buf.String()
	res := Result{Output: out}
	if waitErr == nil {
		res.ExitCode = 0
		return res
	}
	switch {
	case errors.Is(waitErr, context.DeadlineExceeded):
		res.Err = fmt.Errorf(`command timeout after %v`, buf.elapsed())
		res.ExitCode = -1
	case errors.Is(waitErr, context.Canceled):
		res.Err = ErrCanceled
		res.ExitCode = -1
	default:
		res.Err = waitErr
		res.ExitCode = -1
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		}
	}
	return res
}

// startError 区分「命令不存在 / 不可执行」与「启动失败」：前者要给出可操作的提示。
func startError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf(`command not found in PATH: %w`, err)
	}
	if errors.Is(err, syscall.ENOENT) {
		return fmt.Errorf(`command not found in PATH: %w`, err)
	}
	var pathErr *exec.Error
	if errors.As(err, &pathErr) {
		return fmt.Errorf(`command not found in PATH: %w`, err)
	}
	return err
}

// outputBuffer 带上限的命令输出缓冲（超出上限丢弃最旧内容，保留尾部——
// 报错信息通常出现在末尾）。
type outputBuffer struct {
	data      strings.Builder
	limit     int
	startedAt time.Time
	dropped   bool
}

func newOutputBuffer(limit int) *outputBuffer {
	return &outputBuffer{limit: limit, startedAt: time.Now()}
}

// Write 实现 io.Writer（命令输出边产生边累加）
func (b *outputBuffer) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > b.limit {
		kept := b.data.String()
		if len(kept) > b.limit/2 {
			kept = kept[len(kept)-b.limit/2:]
			b.dropped = true
		}
		b.data.Reset()
		_, _ = b.data.WriteString(kept)
	}
	_, _ = b.data.Write(p)
	return len(p), nil
}

// String 返回累计输出（截断过则加省略提示）
func (b *outputBuffer) String() string {
	out := b.data.String()
	if b.dropped {
		return `…（输出过长，前略）` + out
	}
	return out
}

// elapsed 从缓冲创建到现在的耗时（用于超时错误文本）
func (b *outputBuffer) elapsed() time.Duration { return time.Since(b.startedAt) }

// 编译期确认缓冲实现了 io.Writer
var _ io.Writer = (*outputBuffer)(nil)
