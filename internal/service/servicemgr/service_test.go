package servicemgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// service_test.go 执行环境探测与状态查询测试（命令经注入点模拟）。

func TestBinPathAbsolute(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, `svcbin`)
	if err := os.WriteFile(bin, []byte(`#!/bin/sh\n`), 0o755); err != nil {
		t.Fatal(err)
	}
	s := NewService()
	if got := s.binPath([]string{bin}); strings.Compare(got, bin) != 0 {
		t.Fatalf("存在的绝对路径应命中: %q", got)
	}
	if got := s.binPath([]string{filepath.Join(dir, `missing`)}); strings.Compare(got, ``) != 0 {
		t.Fatalf("不存在的路径应返回空: %q", got)
	}
	// 目录不算可执行二进制
	if got := s.binPath([]string{dir}); strings.Compare(got, ``) != 0 {
		t.Fatalf("目录不应命中: %q", got)
	}
}

func TestBinPathGlob(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, `postgres-16-bin`)
	if err := os.WriteFile(bin, []byte(`x`), 0o755); err != nil {
		t.Fatal(err)
	}
	s := NewService()
	if got := s.binPath([]string{filepath.Join(dir, `postgres-*-bin`)}); strings.Compare(got, bin) != 0 {
		t.Fatalf("通配候选应命中匹配项: %q", got)
	}
	if got := s.binPath([]string{filepath.Join(dir, `mysql-*-bin`)}); strings.Compare(got, ``) != 0 {
		t.Fatalf("无匹配的通配应返回空: %q", got)
	}
}

func TestBinPathFirstMatchWins(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, `first`)
	second := filepath.Join(dir, `second`)
	for _, p := range []string{first, second} {
		if err := os.WriteFile(p, []byte(`x`), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := NewService()
	if got := s.binPath([]string{filepath.Join(dir, `missing`), second, first}); strings.Compare(got, second) != 0 {
		t.Fatalf("应命中首个可用候选: %q", got)
	}
}

func TestEnvironmentHints(t *testing.T) {
	s := NewService()
	s.systemdFn = func() bool { return false }
	info := s.Environment()
	if info.Systemd {
		t.Fatal("注入无 systemd 时应返回 Systemd=false")
	}
	if !strings.Contains(info.Hint, `systemd`) {
		t.Fatalf("无 systemd 时应给出提示: %q", info.Hint)
	}
}

func TestFillNativeVersionExtract(t *testing.T) {
	// 版本探测：输出中提取主版本号；错误但无输出时静默跳过
	entry := &servicemgrdata.Entry{Name: `fake`, VersionArgs: []string{`-v`}}
	st := &servicemgrdata.Status{ActiveState: `unknown`}
	s := NewService()
	s.runFn = func(int, string, ...string) gcsexec.Result {
		return gcsexec.Result{Output: `fake version: v1.2.3 (built 2026)`}
	}
	s.fillNativeVersion(st, entry, `/usr/bin/fake`)
	if strings.Compare(st.Version, `1.2.3`) != 0 {
		t.Fatalf("应提取主版本号: %q", st.Version)
	}

	// 执行失败且无输出 → 版本保持空，不留痕报错
	s.runFn = func(int, string, ...string) gcsexec.Result {
		return gcsexec.Result{Err: os.ErrPermission}
	}
	st2 := &servicemgrdata.Status{ActiveState: `unknown`}
	s.fillNativeVersion(st2, entry, `/usr/bin/fake`)
	if strings.Compare(st2.Version, ``) != 0 {
		t.Fatalf("失败探测不应产生版本号: %q", st2.Version)
	}
}

func TestResolveUnitMissing(t *testing.T) {
	// 测试环境不存在清单 unit 文件 → 返回空
	s := NewService()
	if got := s.resolveUnit([]string{`gopanel-no-such-unit.service`}); strings.Compare(got, ``) != 0 {
		t.Fatalf("不存在的 unit 应返回空: %q", got)
	}
}

func TestStatusOfNativeWithFakeRunner(t *testing.T) {
	// 原生模式：二进制存在 + 模拟 systemctl 输出 → 完整状态
	dir := t.TempDir()
	bin := filepath.Join(dir, `fakesvc`)
	if err := os.WriteFile(bin, []byte(`x`), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &execRecorder{results: []gcsexec.Result{
		{Output: `fakesvc v2.0.1`}, // 版本探测（fillNativeVersion）
		{Output: `active`},         // systemctl is-active
		{Output: `enabled`},        // systemctl is-enabled
	}}
	s := &Service{
		Timeout:   defaultTimeout,
		runFn:     r.run,
		systemdFn: func() bool { return true },
	}
	entry := &servicemgrdata.Entry{
		Name:        `fakesvc`,
		Units:       []string{`fakesvc.service`},
		Binaries:    []string{bin},
		VersionArgs: []string{`-v`},
	}
	st := s.statusOf(entry, nil, ``)
	if !st.Installed || !st.Running || strings.Compare(st.ActiveState, `active`) != 0 || !st.Enabled {
		t.Fatalf("原生状态不符: %+v", st)
	}
	if strings.Compare(st.Version, `2.0.1`) != 0 {
		t.Fatalf("版本提取不符: %q", st.Version)
	}
	if strings.Compare(st.Unit, `fakesvc.service`) != 0 {
		t.Fatalf("unit 应回退主 unit: %q", st.Unit)
	}
	if strings.Compare(st.RunMode, servicemgrdata.ModeNative) != 0 {
		t.Fatalf("无容器时应为 native 模式: %q", st.RunMode)
	}
}

func TestStatusWithSelectionUnknown(t *testing.T) {
	s := NewService()
	if st := s.StatusWithSelection(`not-in-catalog`, ``); st != nil {
		t.Fatalf("清单外服务应返回 nil: %+v", st)
	}
}

func TestSnapshotShape(t *testing.T) {
	// 总览包含清单内全部服务（不校验具体状态，仅结构）
	s := NewService()
	s.listFn = func() []container.Summary { return nil }
	snap := s.Snapshot()
	if snap == nil || snap.Environment == nil {
		t.Fatal("快照应含环境信息")
	}
	if len(snap.Services) != len(catalog) {
		t.Fatalf("服务数量应与清单一致: %d != %d", len(snap.Services), len(catalog))
	}
}
