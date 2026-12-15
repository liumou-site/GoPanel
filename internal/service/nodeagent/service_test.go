package nodeagent

import (
	"os"
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"go.uber.org/goleak"
)

// TestMain 固定测试主密钥为环境变量，避免测试依赖或污染本机密钥文件；
// 同时用 goleak 断言测试结束后没有遗留 goroutine。
func TestMain(m *testing.M) {
	_ = os.Setenv(secret.EnvKey, `gopanel-nodeagent-test-key`)
	goleak.VerifyTestMain(m)
}

// newTestService 起一个带独立临时库的服务实例（KV 表已迁移）。
func newTestService(t *testing.T) *Service {
	t.Helper()
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "nodeagent.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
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
	return New()
}
