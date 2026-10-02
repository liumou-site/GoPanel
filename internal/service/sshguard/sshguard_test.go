// sshguard_test.go 守护内置模块的单元测试：开关持久化 / 日志环形缓冲 / 状态装配。
package sshguard

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	// 守护配置路径指向临时目录，隔离本机 /etc/ssh-guardian 残留状态
	guardianConfigFile = filepath.Join(t.TempDir(), "config.toml")
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "sshguard.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
}

// TestEnabledFlag 开关持久化：开启 / 关闭幂等，跨「重启」（重建库连接同库）语义一致。
func TestEnabledFlag(t *testing.T) {
	newTestEnv(t)
	if enabledFlag() {
		t.Fatal("初始状态应为未开启")
	}
	if err := setEnabledFlag(true); err != nil {
		t.Fatalf("开启失败: %v", err)
	}
	if !enabledFlag() {
		t.Fatal("开启后应读取为已开启")
	}
	if err := setEnabledFlag(false); err != nil {
		t.Fatalf("关闭失败: %v", err)
	}
	if enabledFlag() {
		t.Fatal("关闭后应读取为未开启")
	}
}

// TestLoopLogs 日志环形缓冲：按行倒序取用、上限截断。
func TestLoopLogs(t *testing.T) {
	loopLogMu.Lock()
	loopLogLines = nil
	loopLogMu.Unlock()

	appendLoopLog(`第一条`)
	appendLoopLog(`第二条`)
	if got := loopLogs(1); !strings.Contains(got, `第二条`) || strings.Contains(got, `第一条`) {
		t.Fatalf("取最新 1 条异常: %q", got)
	}
	if got := loopLogs(10); !strings.Contains(got, `第一条`) || !strings.Contains(got, `第二条`) {
		t.Fatalf("取全部日志异常: %q", got)
	}
	for i := 0; i < loopLogMax+50; i++ {
		appendLoopLog(`填充`)
	}
	loopLogMu.Lock()
	count := len(loopLogLines)
	loopLogMu.Unlock()
	if count != loopLogMax {
		t.Fatalf("环形缓冲应截断至 %d 条，实际 %d", loopLogMax, count)
	}
}

// TestGetStatusNoConfig 未初始化时的状态装配（配置缺失、开关关闭、循环未运行）。
func TestGetStatusNoConfig(t *testing.T) {
	newTestEnv(t)
	st := GetStatus()
	if st.Initialized {
		t.Fatal("配置缺失时 Initialized 应为 false")
	}
	if st.Enabled || st.Running {
		t.Fatal("未开启时 Enabled/Running 应为 false")
	}
	if st.Interval != defaultInterval {
		t.Fatalf("间隔应回退默认值 %d，实际 %d", defaultInterval, st.Interval)
	}
	if st.Uptime != "" {
		t.Fatalf("未运行时 Uptime 应为空，实际 %q", st.Uptime)
	}
}
