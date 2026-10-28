package task

import (
	"context"
	"strings"
	"testing"
	"time"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
)

// TestTaskRecordsCommands 任务必须留下「跑了什么命令」：命令行原文进任务行、
// 进日志文件，重复执行的同一条命令只记一次（重试不刷屏）。
func TestTaskRecordsCommands(t *testing.T) {
	svc := newTestService(t)
	id, err := svc.Start(StartOptions{Type: taskdata.TypeService, Name: `命令记录测试`},
		Step{Name: `执行`, Fn: func(ctx context.Context, r *Runner) error {
			r.Command(`docker compose -f /opt/app/compose.yaml up -d`)
			r.Command(`docker compose -f /opt/app/compose.yaml up -d`) // 重试：不应重复
			r.Command(`  `)                                            // 空白忽略
			r.Command(`systemctl daemon-reload`)
			return nil
		}},
	)
	if err != nil {
		t.Fatalf(`创建任务: %v`, err)
	}
	waitFor(t, 3*time.Second, func() bool {
		m, _ := svc.Get(id)
		return m != nil && m.IsTerminal()
	})
	m, err := svc.Get(id)
	if err != nil {
		t.Fatalf(`读取任务: %v`, err)
	}
	lines := strings.Split(m.Commands, "\n")
	if len(lines) != 2 {
		t.Fatalf(`应记 2 条命令（去重后），实际 %d：%q`, len(lines), m.Commands)
	}
	if lines[0] != `docker compose -f /opt/app/compose.yaml up -d` || lines[1] != `systemctl daemon-reload` {
		t.Fatalf(`命令行原文不符: %q`, lines)
	}
	// 日志文件里也要能看到命令行（带 $ 前缀，便于和输出区分）
	logs, err := svc.Logs(id)
	if err != nil {
		t.Fatalf(`读取日志: %v`, err)
	}
	if strings.Count(logs, `$ docker compose -f /opt/app/compose.yaml up -d`) != 1 {
		t.Fatalf(`日志应包含命令行且只出现一次: %q`, logs)
	}
}

// TestTaskExecRecordsCommandAndOutput 任务内执行外部命令：命令进记录，
// 输出逐行进日志（调用方不必自己搬运 Output）。
func TestTaskExecRecordsCommandAndOutput(t *testing.T) {
	svc := newTestService(t)
	id, err := svc.Start(StartOptions{Type: taskdata.TypeService, Name: `命令执行测试`},
		Step{Name: `执行`, Fn: func(ctx context.Context, r *Runner) error {
			res := r.Exec(ctx, 10, `echo`, `hello`, `world`)
			if res.Err != nil {
				return res.Err
			}
			return nil
		}},
	)
	if err != nil {
		t.Fatalf(`创建任务: %v`, err)
	}
	waitFor(t, 5*time.Second, func() bool {
		m, _ := svc.Get(id)
		return m != nil && m.IsTerminal()
	})
	m, _ := svc.Get(id)
	if m.Status != taskdata.StatusSuccess {
		t.Fatalf(`任务应成功: %s %s`, m.Status, m.ErrorMsg)
	}
	if !strings.Contains(m.Commands, `echo hello world`) {
		t.Fatalf(`应记录执行的命令: %q`, m.Commands)
	}
	logs, _ := svc.Logs(id)
	if !strings.Contains(logs, `hello world`) {
		t.Fatalf(`命令输出应进日志: %q`, logs)
	}
}

// TestCommandLine 命令行渲染：含特殊字符的参数加引号，可直接复制到终端。
func TestCommandLine(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{`docker`, []string{`compose`, `-f`, `/opt/a/compose.yaml`, `up`, `-d`},
			`docker compose -f /opt/a/compose.yaml up -d`},
		{`echo`, []string{`hello world`}, `echo 'hello world'`},
		{`sh`, []string{`-c`, `echo "x"`}, `sh -c 'echo "x"'`},
		{`printf`, []string{`it's`}, `printf 'it'\''s'`},
		{`cmd`, []string{``}, `cmd ''`},
	}
	for _, tc := range cases {
		if got := CommandLine(tc.name, tc.args...); got != tc.want {
			t.Errorf("CommandLine(%q, %v) = %q，期望 %q", tc.name, tc.args, got, tc.want)
		}
	}
}

// TestJoinCommandsKeepsRecent 命令行文本超限时保留最近的（丢最旧），
// 且单条超长时截断而不是整份丢弃。
func TestJoinCommandsKeepsRecent(t *testing.T) {
	lines := make([]string, 0, commandsKeepLines+10)
	for i := 0; i < commandsKeepLines+10; i++ {
		lines = append(lines, `cmd`)
	}
	if got := len(strings.Split(joinCommands(lines), "\n")); got != commandsKeepLines {
		t.Fatalf(`应保留 %d 条，实际 %d`, commandsKeepLines, got)
	}
	huge := strings.Repeat(`a`, commandsKeepBytes+100)
	got := joinCommands([]string{huge})
	if len(got) > commandsKeepBytes+32 || !strings.HasSuffix(got, `已截断）`) {
		t.Fatalf(`单条超长命令应截断: len=%d`, len(got))
	}
}
