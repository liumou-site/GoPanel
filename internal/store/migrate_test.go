package store

import (
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// dropLegacyTables 幂等删除已移除功能遗留的 sshfs_mount 表（含数据），
// 表不存在时不报错，重复执行无副作用。
func TestDropLegacyTables(t *testing.T) {
	db, err := Open(config.DB{Type: "sqlite", Database: t.TempDir() + "/gopanel.db"})
	if err != nil {
		t.Fatalf("SQLite 连接失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})

	// 表不存在时首次执行应无操作、不报错
	if err := dropLegacyTables(db); err != nil {
		t.Fatalf("表不存在时清理应无副作用: %v", err)
	}

	// 建出遗留表并插入一行，模拟存量数据
	if err := db.Exec(`CREATE TABLE sshfs_mount (id INTEGER, name TEXT)`).Error; err != nil {
		t.Fatalf("创建遗留表失败: %v", err)
	}
	if err := db.Exec(`INSERT INTO sshfs_mount (id, name) VALUES (1, 'legacy')`).Error; err != nil {
		t.Fatalf("插入存量数据失败: %v", err)
	}
	if !db.Migrator().HasTable(`sshfs_mount`) {
		t.Fatal("前置条件：遗留表应存在")
	}

	// 清理后表应消失
	if err := dropLegacyTables(db); err != nil {
		t.Fatalf("清理遗留表失败: %v", err)
	}
	if db.Migrator().HasTable(`sshfs_mount`) {
		t.Fatal("清理后 sshfs_mount 表应被删除")
	}

	// 再次执行仍无副作用
	if err := dropLegacyTables(db); err != nil {
		t.Fatalf("重复清理应无副作用: %v", err)
	}
}
