package container

import (
	"strings"
	"testing"
)

// daemon_logs_test.go 守护进程日志读取的口径测试。
// journalctl / 日志文件都依赖真实环境，这里只测能确定的部分：行数统计与
// 「取不到日志时不报错、给说明」这条契约。

func TestCountLines(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{``, 0},
		{"   \n ", 0},
		{`a`, 1},
		{"a\nb", 2},
		{"a\nb\n", 2}, // 尾换行不计作一行
	}
	for _, tc := range cases {
		if got := countLines(tc.in); got != tc.want {
			t.Errorf("countLines(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

// TestDaemonServiceLogsNeverPanics 无 root / 无 systemd 环境下也必须返回
// 结构体（而不是 nil 或 panic），且取不到时 Note 有说明。
func TestDaemonServiceLogsNeverPanics(t *testing.T) {
	s := &Service{}
	got := s.DaemonServiceLogs()
	if got == nil {
		t.Fatal("日志读取结果不应为 nil")
	}
	if got.LineCount == 0 && !strings.Contains(got.Note, `未读取到`) {
		t.Fatalf("取不到日志时应给出说明，实际 note=%q", got.Note)
	}
	if got.LineCount > 0 && strings.Compare(got.Source, ``) == 0 {
		t.Fatal("有日志时必须标明来源")
	}
}
