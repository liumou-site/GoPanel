package gcsexec

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestIsNotFound 命令不存在/不可执行时的判定
func TestIsNotFound(t *testing.T) {
	if IsNotFound(Result{Err: nil}) {
		t.Fatal(`Err 为 nil 不应判定为 not found`)
	}
	if IsNotFound(Result{Err: errors.New(`command 'xxx' not found in PATH`)}) == false {
		t.Fatal(`not found in PATH 应判定为 not found`)
	}
	if IsNotFound(Result{Err: errors.New(`command 'xxx' is not executable`)}) == false {
		t.Fatal(`not executable 应判定为 not found`)
	}
	if IsNotFound(Result{Err: errors.New(`command timeout after 600s`)}) {
		t.Fatal(`超时不应当判定为 not found`)
	}
}

// TestIsTimeout 超时判定
func TestIsTimeout(t *testing.T) {
	if IsTimeout(Result{Err: errors.New(`command timeout after 600s`)}) == false {
		t.Fatal(`timeout 消息应判定为超时`)
	}
	if IsTimeout(Result{Err: errors.New(`exit status 127`)}) {
		t.Fatal(`退出码错误不应判定为超时`)
	}
}

// TestRunNotFound 执行不存在的命令应返回 not found 而非裸错误
func TestRunNotFound(t *testing.T) {
	res := Run(3, `gopanel-no-such-command-xyz`)
	if !IsNotFound(res) {
		t.Fatalf(`不存在的命令应判定为 not found，实际 Err=%v ExitCode=%d`, res.Err, res.ExitCode)
	}
}

// TestLookPath 在 PATH 中查找可执行文件（按当前系统取一个必然存在的命令）
func TestLookPath(t *testing.T) {
	name := `sh`
	if strings.Compare(runtime.GOOS, `windows`) == 0 {
		name = `cmd.exe`
	}
	if p := LookPath(name); strings.Compare(p, ``) == 0 {
		t.Fatalf(`%s 应能在 PATH 中找到`, name)
	}
	if p := LookPath(`gopanel-no-such-command-xyz`); strings.Compare(p, ``) != 0 {
		t.Fatalf(`不存在的命令不应被找到: %s`, p)
	}
}

// TestScriptShell 脚本解释器总能解析出一个非空值（bash 或 sh 回退）
func TestScriptShell(t *testing.T) {
	if s := scriptShell(); strings.Compare(s, ``) == 0 {
		t.Fatal(`脚本解释器不应为空`)
	}
}

// TestShellSingleQuote 单引号转义应保证任意取值按字面量传递
func TestShellSingleQuote(t *testing.T) {
	cases := map[string]string{
		`plain`: `'plain'`,
		`a b`:   `'a b'`,
		`a'b`:   `'a'\''b'`,
		`$HOME`: `'$HOME'`,
		"line\nbreak": `'line
break'`,
	}
	for in, want := range cases {
		if got := shellSingleQuote(in); strings.Compare(got, want) != 0 {
			t.Errorf(`shellSingleQuote(%q) = %q, want %q`, in, got, want)
		}
	}
}

// TestRunCtxCancel 上下文取消应立即结束命令（不等超时）：
// 「强制终止」能让 docker compose 之类的长命令当场停下。
func TestRunCtxCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	res := RunCtx(ctx, 30, `sleep`, `10`)
	if !errors.Is(res.Err, ErrCanceled) {
		t.Fatalf(`取消后应返回 ErrCanceled，实际: %v`, res.Err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf(`取消应立即生效，实际耗时 %s`, elapsed)
	}
}

// TestRunCtxNormal 未取消时行为与 Run 一致（退出码与输出正常带出）
func TestRunCtxNormal(t *testing.T) {
	res := RunCtx(context.Background(), 10, `echo`, `hello`)
	if res.Err != nil || res.ExitCode != 0 {
		t.Fatalf(`正常执行应成功，实际 err=%v code=%d`, res.Err, res.ExitCode)
	}
	if !strings.Contains(res.Output, `hello`) {
		t.Fatalf(`输出应包含 hello，实际 %q`, res.Output)
	}
}

// TestRunCtxTimeout 超时仍按原语义判为 timeout（错误文本含 timeout）
func TestRunCtxTimeout(t *testing.T) {
	res := RunCtx(context.Background(), 1, `sleep`, `5`)
	if !IsTimeout(res) {
		t.Fatalf(`应判定为超时，实际: %v`, res.Err)
	}
}

// TestRunExitCodeAndNotFound 退出码与「命令不存在」的判定口径：
//   - 非零退出 → ExitCode = 实际退出码，Err != nil（与 Result 注释一致）；
//   - 命令不存在 → ExitCode = -1（而非 0），Err 非空且能被 IsNotFound 识别。
//
// 若退出码被错填成 0，调用方的 `res.Err == nil` / `res.ExitCode == 0` 判定会
// 把「命令没找到」当成成功，典型的后果是查询操作返回空结果而界面显示正常。
func TestRunExitCodeAndNotFound(t *testing.T) {
	res := Run(3, `gopanel-no-such-command-xyz`)
	if res.ExitCode != -1 {
		t.Fatalf(`命令不存在时 ExitCode 应为 -1，实际 %d`, res.ExitCode)
	}
	if !IsNotFound(res) {
		t.Fatalf(`命令不存在应判定为 not found，实际 Err=%v`, res.Err)
	}
	res = Run(10, `sh`, `-c`, `exit 3`)
	if res.ExitCode != 3 {
		t.Fatalf(`非零退出时 ExitCode 应为 3，实际 %d`, res.ExitCode)
	}
	if res.Err == nil {
		t.Fatal(`非零退出应带上错误，否则调用方无法感知失败`)
	}
}
