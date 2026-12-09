package store

import (
	"strings"
	"testing"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// 类型非法时直接给出可定位错误，不进入重试循环
func TestOpenRejectsUnsupportedType(t *testing.T) {
	t.Setenv("GOPANEL_DB_RETRY", "1")
	_, err := Open(config.DB{Type: "oracle"})
	if err == nil {
		t.Fatal("非法数据库类型应报错")
	}
	if !strings.Contains(err.Error(), "oracle") {
		t.Fatalf("错误信息缺少原始类型: %v", err)
	}
}

// 外部库缺少库名时立即失败：不要进入重试循环，更不能让驱动把
// sslmode 之类的后续参数误解析成库名（统计端启动日志里的
// `database "sslmode=disable" does not exist` 就是这条链路）。
func TestOpenRejectsEmptyExternalDatabase(t *testing.T) {
	t.Setenv("GOPANEL_DB_RETRY", "9")
	_, err := Open(config.DB{Type: "postgres", Host: "127.0.0.1:5432", User: "u"})
	if err == nil {
		t.Fatal("外部库缺少库名应直接报错")
	}
	if !strings.Contains(err.Error(), "GOPANEL_DB_DATABASE") || !strings.Contains(err.Error(), "库名") {
		t.Fatalf("错误信息应点名缺库名与对应环境变量: %v", err)
	}
}

// SQLite 连接可用：覆盖「空类型回退默认」之外的实际建连路径
func TestOpenSQLite(t *testing.T) {
	db, err := Open(config.DB{Type: "sqlite", Database: t.TempDir() + "/gopanel.db"})
	if err != nil {
		t.Fatalf("SQLite 连接失败: %v", err)
	}
	// 立即关闭，避免 Windows 下临时目录因文件句柄占用而无法清理
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.Exec(`CREATE TABLE t_probe (id INTEGER)`).Error; err != nil {
		t.Fatalf("SQLite 执行失败: %v", err)
	}
}

// 连接失败的错误信息需包含次数、脱敏摘要，且不得泄露密码
func TestOpenFailureErrorIsRedacted(t *testing.T) {
	t.Setenv("GOPANEL_DB_RETRY", "2")
	t.Setenv("GOPANEL_DB_RETRY_INTERVAL", "10ms")

	start := time.Now()
	_, err := Open(config.DB{
		Type:     "mysql",
		Host:     "127.0.0.1:1", // 必然连不上
		User:     "u",
		Password: "sup3rsecret",
		Database: "d",
	})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("连接失败应返回错误")
	}
	msg := err.Error()
	if strings.Contains(msg, "sup3rsecret") {
		t.Fatalf("错误信息泄露密码: %s", msg)
	}
	for _, want := range []string{"已重试 2 次", "type=mysql", "host=127.0.0.1:1"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("错误信息缺少 %q: %s", want, msg)
		}
	}
	// 重试间隔生效（2 次尝试 = 至少 1 个间隔）
	if elapsed < 10*time.Millisecond {
		t.Fatalf("重试间隔未生效，耗时 %s", elapsed)
	}
}

// 重试参数取值：环境变量生效、非法值回退默认
func TestRetryPolicy(t *testing.T) {
	t.Setenv("GOPANEL_DB_RETRY", "7")
	t.Setenv("GOPANEL_DB_RETRY_INTERVAL", "250ms")
	times, interval := retryPolicy()
	if times != 7 {
		t.Fatalf("GOPANEL_DB_RETRY 未生效: %d", times)
	}
	if interval != 250*time.Millisecond {
		t.Fatalf("GOPANEL_DB_RETRY_INTERVAL 未生效: %s", interval)
	}

	t.Setenv("GOPANEL_DB_RETRY", "abc")
	t.Setenv("GOPANEL_DB_RETRY_INTERVAL", "not-a-duration")
	times, interval = retryPolicy()
	if times != defaultRetry || interval != defaultRetryInterval {
		t.Fatalf("非法取值应回退默认: %d %s", times, interval)
	}
}
