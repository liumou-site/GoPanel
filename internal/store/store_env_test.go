package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
)

func TestEnvInt(t *testing.T) {
	t.Setenv(config.EnvDBMaxOpen, "")
	if got := envInt(config.PoolEnvKeys.MaxOpen, 100); got != 100 {
		t.Fatalf("未设置时应取默认值: %d", got)
	}
	t.Setenv(config.EnvDBMaxOpen, " 42 ")
	if got := envInt(config.PoolEnvKeys.MaxOpen, 100); got != 42 {
		t.Fatalf("应解析整型: %d", got)
	}
	for _, bad := range []string{"abc", "0", "-5"} {
		t.Setenv(config.EnvDBMaxOpen, bad)
		if got := envInt(config.PoolEnvKeys.MaxOpen, 100); got != 100 {
			t.Fatalf("非法值 %q 应回退默认值: %d", bad, got)
		}
	}
}

func TestEnvDuration(t *testing.T) {
	t.Setenv(config.EnvDBConnectTimeout, "")
	if got := envDuration(config.PoolEnvKeys.ConnectTimeout, defaultConnectTimeout); got != 10*time.Second {
		t.Fatalf("未设置时应取默认值: %s", got)
	}
	t.Setenv(config.EnvDBConnectTimeout, "1500ms")
	if got := envDuration(config.PoolEnvKeys.ConnectTimeout, defaultConnectTimeout); got != 1500*time.Millisecond {
		t.Fatalf("应解析时长: %s", got)
	}
	for _, bad := range []string{"10", "abc", "-1s", "0s"} {
		t.Setenv(config.EnvDBConnectTimeout, bad)
		if got := envDuration(config.PoolEnvKeys.ConnectTimeout, defaultConnectTimeout); got != defaultConnectTimeout {
			t.Fatalf("非法值 %q 应回退默认值: %s", bad, got)
		}
	}
}

func TestRetryable(t *testing.T) {
	retryableErrs := []error{
		errors.New("dial tcp 127.0.0.1:5432: connect: connection refused"),
		errors.New("i/o timeout"),
		errors.New("连接数据库超时（10s）"),
		errors.New("the database system is starting up"),
	}
	for _, err := range retryableErrs {
		if !retryable(err) {
			t.Errorf("应判定为可重试: %v", err)
		}
	}
	for _, err := range []error{nil, gorm.ErrInvalidDB, errors.New("不支持的数据库类型: \"foo\"")} {
		if retryable(err) {
			t.Errorf("不应重试: %v", err)
		}
	}
}

// TestOpenUnsupportedType 类型不支持时立即返回，不进入重试等待。
func TestOpenUnsupportedType(t *testing.T) {
	start := time.Now()
	_, err := Open(config.DB{Type: "oracle"})
	if err == nil {
		t.Fatal("不支持的数据库类型应报错")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("不应重试等待: 耗时 %s", elapsed)
	}
}

// TestOpenSQLiteNoRetry SQLite 属本地文件库，出错应立即失败而非按重试次数等待。
func TestOpenSQLiteNoRetry(t *testing.T) {
	t.Setenv(config.EnvDBRetry, "5")
	t.Setenv(config.EnvDBRetryInterval, "1s")
	start := time.Now()
	// 触发 sqlite 打开失败：指向临时目录中一个以 .db 命名的「目录」占位。
	// 跨平台可靠（Linux /proc 路径在 Windows 上会解析为相对路径而可创建，不能复用）。
	blocked := filepath.Join(t.TempDir(), "blocked.db")
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatalf("建目录占位失败: %v", err)
	}
	if _, err := Open(config.DB{Type: "sqlite", Database: blocked}); err == nil {
		t.Fatal("指向目录应报错")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("SQLite 不应重试等待: 耗时 %s", elapsed)
	}
}

// TestOpenSQLiteAppliesPool SQLite 连接可用时会应用连接池参数（不阻塞、不报错）。
func TestOpenSQLiteAppliesPool(t *testing.T) {
	t.Setenv(config.EnvDBMaxIdle, "3")
	t.Setenv(config.EnvDBMaxOpen, "7")
	t.Setenv(config.EnvDBConnectTimeout, "5s")
	t.Setenv(config.EnvDBRetry, "1")
	t.Setenv(config.EnvDBRetryInterval, "10ms")

	db, err := Open(config.DB{Type: "sqlite", Database: t.TempDir() + "/gopanel.db"})
	if err != nil {
		t.Fatalf("打开 sqlite 失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("获取底层连接失败: %v", err)
	}
	if got := sqlDB.Stats().MaxOpenConnections; got != 7 {
		t.Fatalf("连接池最大连接数 = %d, want 7", got)
	}
}
