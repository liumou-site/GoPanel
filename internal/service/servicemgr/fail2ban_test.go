// fail2ban_test.go Fail2ban 文本解析与安装入口校验的单元测试。
package servicemgr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestParseJailList(t *testing.T) {
	out := "Status\n|- Number of jail:\t3\n`- Jail list:\tsshd, nginx-badbot , recidive\n"
	got := parseJailList(out)
	if len(got) != 3 || strings.Compare(got[0], `sshd`) != 0 || strings.Compare(got[2], `recidive`) != 0 {
		t.Fatalf("解析 jail 清单不符: %v", got)
	}
	if got := parseJailList(``); got != nil {
		t.Fatalf("空输出应返回 nil: %v", got)
	}
}

func TestStatusFieldInt(t *testing.T) {
	out := "Status for the jail: sshd\n|- Currently banned:\t5\n`- Total banned:\t42\n"
	if got := statusFieldInt(out, `Currently banned`); got != 5 {
		t.Fatalf("Currently banned 应为 5，实际 %d", got)
	}
	if got := statusFieldInt(out, `Total banned`); got != 42 {
		t.Fatalf("Total banned 应为 42，实际 %d", got)
	}
	if got := statusFieldInt(out, `Not exists`); got != 0 {
		t.Fatalf("缺失字段应为 0，实际 %d", got)
	}
}

func TestStatusFieldValueBannedIPs(t *testing.T) {
	out := "Status for the jail: sshd\n`- Banned IP list:\t1.2.3.4 5.6.7.8\n"
	if got := statusFieldValue(out, `Banned IP list`); strings.Compare(got, `1.2.3.4 5.6.7.8`) != 0 {
		t.Fatalf("IP 清单解析不符: %q", got)
	}
}

func TestStatusFieldValueEmptyBannedList(t *testing.T) {
	// Banned IP list 行存在但值为空：命中字段返回空串，字段名出现在值尾部不误判
	out := "`- Banned IP list:\t\n"
	if got := statusFieldValue(out, `Banned IP list`); strings.Compare(got, ``) != 0 {
		t.Fatalf("空 IP 清单应为空串: %q", got)
	}
}

func TestInstallTaskRejectsUnknownAndUnsupported(t *testing.T) {
	s := NewService()
	if _, err := s.InstallTask(`not-in-catalog`); !errors.Is(err, ErrNotFound) {
		t.Fatalf("清单外服务应返回 ErrNotFound: %v", err)
	}
	if _, err := s.InstallTask(`mysql`); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("mysql 不在安装清单，应返回 ErrInvalidInput: %v", err)
	}
}

func TestSupportsInstall(t *testing.T) {
	for _, name := range InstallableServices() {
		if !SupportsInstall(name) {
			t.Fatalf("服务 %s 应支持在线安装", name)
		}
	}
	if SupportsInstall(`redis`) {
		t.Fatalf("redis 不应支持在线安装")
	}
}

// logSink 记录 runStreamed 的逐行日志（模拟 tasksvc.Runner.Logf / Command）
type logSink struct {
	lines []string
	cmds  []string
}

func (s *logSink) Logf(format string, args ...any) {
	s.lines = append(s.lines, fmt.Sprintf(format, args...))
}

func (s *logSink) Command(command string) {
	s.cmds = append(s.cmds, command)
}

func TestRunStreamedCapturesLines(t *testing.T) {
	sink := &logSink{}
	if err := runStreamed(context.Background(), sink, `echo`, `hello`, `world`); err != nil {
		t.Fatalf("echo 执行失败: %v", err)
	}
	joined := strings.Join(sink.lines, "\n")
	if !strings.Contains(joined, `▶ 执行：echo hello world`) {
		t.Fatalf("日志应包含执行命令行，实际: %q", joined)
	}
	if !strings.Contains(joined, `hello world`) {
		t.Fatalf("日志应包含命令输出，实际: %q", joined)
	}
	// 完整命令必须进任务中心记录（任务记录里能直接复制复现）
	if len(sink.cmds) != 1 || strings.Compare(sink.cmds[0], `echo hello world`) != 0 {
		t.Fatalf("应记录完整命令，实际: %v", sink.cmds)
	}
}

func TestRunStreamedReportsFailure(t *testing.T) {
	sink := &logSink{}
	err := runStreamed(context.Background(), sink, `false`)
	if err == nil {
		t.Fatalf("非零退出应返回错误")
	}
	// 失败原因里要带上完整命令：用户不必翻日志就知道是哪条命令挂了
	if !strings.Contains(err.Error(), `命令 false 执行失败`) {
		t.Fatalf("错误应包含完整命令，实际: %v", err)
	}
}
