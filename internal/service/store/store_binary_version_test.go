// store_binary_version_test.go 二进制应用版本探测的单测：输出解析、路径校验、
// 执行失败降级与缓存命中（执行入口替换为桩，不 spawn 真实子进程）。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

func TestParseStoreBinaryVersionOutput(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   string
	}{
		{name: `名称加版本`, output: `sshfs-go v0.4.2`, want: `v0.4.2`},
		{name: `纯版本`, output: `v1.2.3`, want: `v1.2.3`},
		{name: `无 v 前缀`, output: `1.2.3`, want: `1.2.3`},
		{name: `带标签`, output: `version: 1.2.3-beta.1`, want: `1.2.3-beta.1`},
		{name: `多行取首个`, output: "Copyright 2026\napp version 2.0.1\nbuilt 2.9.9", want: `2.0.1`},
		{name: `无版本号`, output: `usage: app [-v]`, want: ``},
		{name: `仅日期`, output: `built 2026-11-17`, want: ``},
		{name: `空输出`, output: ``, want: ``},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseStoreBinaryVersionOutput(c.output); strings.Compare(got, c.want) != 0 {
				t.Fatalf(`解析不符：got %q want %q`, got, c.want)
			}
		})
	}
}

// stubBinaryVersionRunner 替换命令执行入口并返回调用计数
func stubBinaryVersionRunner(t *testing.T, res gcsexec.Result) *int {
	t.Helper()
	calls := 0
	old := storeBinaryVersionRunner
	storeBinaryVersionRunner = func(int, string, ...string) gcsexec.Result {
		calls++
		return res
	}
	t.Cleanup(func() { storeBinaryVersionRunner = old })
	return &calls
}

// writeFakeBinary 在工作目录内落一个占位可执行文件（探测只做 os.Stat，不真执行）
func writeFakeBinary(t *testing.T, workDir, rel string) {
	t.Helper()
	path := filepath.Join(workDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf(`创建目录失败: %v`, err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf(`写入占位可执行文件失败: %v`, err)
	}
}

func TestStoreBinaryProbeVersion(t *testing.T) {
	workDir := t.TempDir()
	writeFakeBinary(t, workDir, `pkg/sshfs-go`)
	calls := stubBinaryVersionRunner(t, gcsexec.Result{Output: `sshfs-go v0.4.2`})

	if v, ok := storeBinaryProbeVersion(workDir, `pkg/sshfs-go`, `-v`); !ok || strings.Compare(v, `v0.4.2`) != 0 {
		t.Fatalf(`首次探测应取到版本: v=%q ok=%v`, v, ok)
	}
	// 第二次命中缓存，不再执行命令
	if v, ok := storeBinaryProbeVersion(workDir, `pkg/sshfs-go`, `-v`); !ok || strings.Compare(v, `v0.4.2`) != 0 {
		t.Fatalf(`缓存命中应返回同一版本: v=%q ok=%v`, v, ok)
	}
	if *calls != 1 {
		t.Fatalf(`缓存命中不应重复执行命令，实际调用 %d 次`, *calls)
	}
}

// TestClearStoreBinaryVersionCache 更新成功后失效缓存，下一次探测必须重新
// 执行命令（否则列表继续展示更新前的实际版本）。
func TestClearStoreBinaryVersionCache(t *testing.T) {
	workDir := t.TempDir()
	writeFakeBinary(t, workDir, `pkg/app`)
	calls := 0
	old := storeBinaryVersionRunner
	storeBinaryVersionRunner = func(int, string, ...string) gcsexec.Result {
		calls++
		return gcsexec.Result{Output: fmt.Sprintf(`app v0.%d.0`, calls)}
	}
	t.Cleanup(func() { storeBinaryVersionRunner = old })

	if v, ok := storeBinaryProbeVersion(workDir, `pkg/app`, `-v`); !ok || strings.Compare(v, `v0.1.0`) != 0 {
		t.Fatalf(`首次探测结果异常: v=%q ok=%v`, v, ok)
	}
	clearStoreBinaryVersionCache(workDir, `pkg/app`)
	if v, ok := storeBinaryProbeVersion(workDir, `pkg/app`, `-v`); !ok || strings.Compare(v, `v0.2.0`) != 0 {
		t.Fatalf(`清缓存后应重新探测: v=%q ok=%v`, v, ok)
	}
	if calls != 2 {
		t.Fatalf(`清缓存后应重新执行探测，实际调用 %d 次`, calls)
	}
}

func TestStoreBinaryProbeVersionFallback(t *testing.T) {
	workDir := t.TempDir()
	writeFakeBinary(t, workDir, `app`)

	cases := []struct {
		name       string
		workDir    string
		binaryPath string
		versionArg string
		result     gcsexec.Result
	}{
		{name: `未声明参数`, workDir: workDir, binaryPath: `app`, versionArg: ``, result: gcsexec.Result{Output: `v1.0.0`}},
		{name: `文件不存在`, workDir: workDir, binaryPath: `missing`, versionArg: `-v`, result: gcsexec.Result{Output: `v1.0.0`}},
		{name: `路径越界`, workDir: workDir, binaryPath: `../app`, versionArg: `-v`, result: gcsexec.Result{Output: `v1.0.0`}},
		{name: `执行失败`, workDir: workDir, binaryPath: `app`, versionArg: `-v`, result: gcsexec.Result{Err: os.ErrNotExist}},
		{name: `输出无版本`, workDir: workDir, binaryPath: `app`, versionArg: `--version`, result: gcsexec.Result{Output: `usage: app`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stubBinaryVersionRunner(t, c.result)
			if v, ok := storeBinaryProbeVersion(c.workDir, c.binaryPath, c.versionArg); ok || strings.Compare(v, ``) != 0 {
				t.Fatalf(`应降级为未探测: v=%q ok=%v`, v, ok)
			}
		})
	}
}
