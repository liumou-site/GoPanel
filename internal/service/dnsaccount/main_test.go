// main_test.go 包级测试初始化：固定凭据主密钥来源，
// 避免测试在工作区写入 data/master.key。
package dnsaccount

import (
	"os"
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"go.uber.org/goleak"
)

// newTestDB 打开临时 SQLite 并迁移，供需要落库的用例使用。
func newTestDB(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "dns-svc.db")})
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

// TestMain 固定凭据主密钥来源并接入 goleak：连接检测按账号并发探测，
// 测试结束后残留的 goroutine 会让本包测试失败，而不是留到线上靠 pprof 排查。
func TestMain(m *testing.M) {
	_ = os.Setenv(secret.EnvKey, "gopanel-dnsaccount-test-key")
	goleak.VerifyTestMain(m)
}
