package gcsexec

import (
	"errors"
	"runtime"
	"testing"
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
	if runtime.GOOS == `windows` {
		name = `cmd.exe`
	}
	if p := LookPath(name); p == `` {
		t.Fatalf(`%s 应能在 PATH 中找到`, name)
	}
	if p := LookPath(`gopanel-no-such-command-xyz`); p != `` {
		t.Fatalf(`不存在的命令不应被找到: %s`, p)
	}
}

// TestScriptShell 脚本解释器总能解析出一个非空值（bash 或 sh 回退）
func TestScriptShell(t *testing.T) {
	if s := scriptShell(); s == `` {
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
		if got := shellSingleQuote(in); got != want {
			t.Errorf(`shellSingleQuote(%q) = %q, want %q`, in, got, want)
		}
	}
}
