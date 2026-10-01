package docker

import (
	"errors"
	"os"
	"testing"
)

// daemon_restart_test.go Docker 守护进程重启的确认校验与真实重启（后者需显式开启）。

func TestRestartDaemonConfirmRejected(t *testing.T) {
	s := &Service{}
	for _, confirm := range []string{``, `确认`, `确认重启Docker`, ` restart `, `重启确认`} {
		if _, err := s.RestartDaemon(confirm); !errors.Is(err, ErrRestartConfirm) {
			t.Errorf("confirm=%q 应拒绝执行并返回 ErrRestartConfirm，实际 %v", confirm, err)
		}
	}
}

// TestRestartDaemonReal 真实重启验证（高危：会重启本机 Docker）。
// 设置环境变量 GOPANEL_TEST_RESTART_DOCKER=1 显式开启，CI 默认跳过。
func TestRestartDaemonReal(t *testing.T) {
	if os.Getenv("GOPANEL_TEST_RESTART_DOCKER") != "1" {
		t.Skip("需要 GOPANEL_TEST_RESTART_DOCKER=1 显式开启（会真实重启本机 Docker）")
	}
	s := &Service{}
	elapsed, err := s.RestartDaemon(RestartConfirmText)
	if err != nil {
		t.Fatalf("重启失败: %v", err)
	}
	if elapsed < 0 {
		t.Fatalf("耗时应为非负秒数: %d", elapsed)
	}
	t.Logf("Docker 已重启并恢复就绪，耗时 %d 秒", elapsed)
}
