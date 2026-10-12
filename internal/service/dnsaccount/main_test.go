// main_test.go 包级测试初始化：固定凭据主密钥来源，
// 避免测试在工作区写入 data/master.key。
package dnsaccount

import (
	"os"
	"path/filepath"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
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

func TestMain(m *testing.M) {
	_ = os.Setenv(secret.EnvKey, "gopanel-dnsaccount-test-key")
	os.Exit(m.Run())
}
