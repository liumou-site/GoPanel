package store

import (
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

func TestMigrateRecordsVersionOnce(t *testing.T) {
	db, err := Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `migrate.db`)})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	defer func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}()
	if err = Migrate(db); err != nil {
		t.Fatalf(`首次迁移失败: %v`, err)
	}
	var count int64
	if err = db.Model(&schemaMigration{}).Count(&count).Error; err != nil || count == 0 {
		t.Fatalf(`应写入迁移版本记录: count=%d err=%v`, count, err)
	}
	if err = Migrate(db); err != nil {
		t.Fatalf(`已迁移库再次调用应跳过且不报错: %v`, err)
	}
	var after int64
	_ = db.Model(&schemaMigration{}).Count(&after).Error
	if after != count {
		t.Fatalf(`重复迁移不应新增版本记录: before=%d after=%d`, count, after)
	}
	if !db.Migrator().HasTable(&schemaMigration{}) {
		t.Fatal(`schema_migrations 表应存在`)
	}
}
