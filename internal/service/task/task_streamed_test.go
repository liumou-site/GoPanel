// task_streamed_test.go 流式任务命令失败错误应附带输出尾部。
package task

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type streamTestLogger struct {
	lines []string
}

func (l *streamTestLogger) Logf(format string, args ...any) {
	l.lines = append(l.lines, strings.TrimSpace(fmt.Sprintf(format, args...)))
}

func (l *streamTestLogger) Command(string) {}

func TestRunStreamedFailureIncludesOutputTail(t *testing.T) {
	log := &streamTestLogger{}
	err := RunStreamed(context.Background(), log,
		[]string{`sh`, `-c`, `echo first-line; echo actual-error-reason >&2; exit 3`}, nil)
	if err == nil {
		t.Fatal("非零退出应返回错误")
	}
	msg := err.Error()
	if !strings.Contains(msg, `命令 sh -c`) || !strings.Contains(msg, `执行失败`) {
		t.Fatalf("错误应包含命令与执行失败说明: %v", err)
	}
	if !strings.Contains(msg, `actual-error-reason`) {
		t.Fatalf("错误应附带命令实际输出: %v", err)
	}
	if !strings.Contains(strings.Join(log.lines, "\n"), `actual-error-reason`) {
		t.Fatalf("流式日志应包含输出: %v", log.lines)
	}
}
