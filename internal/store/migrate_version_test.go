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
	if !db.Migrator().HasTable(`gopanel_user`) || db.Migrator().HasTable(`nging_user`) {
		t.Fatal(`新装库应只创建 gopanel_user`)
	}
}

func TestMigrateRenamesNgingTablesAndDropsLegacySchema(t *testing.T) {
	db, err := Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `legacy.db`)})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	defer func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	}()
	stmts := []string{
		`CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at DATETIME NOT NULL)`,
		`INSERT INTO schema_migrations(version, applied_at) VALUES ('20261220_01_baseline', '2026-01-01 00:00:00')`,
		`CREATE TABLE nging_user (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL, role_ids TEXT NOT NULL)`,
		`CREATE TABLE nging_kv (id INTEGER PRIMARY KEY AUTOINCREMENT, key TEXT NOT NULL)`,
		`CREATE TABLE nging_config (id INTEGER PRIMARY KEY AUTOINCREMENT)`,
		`CREATE TABLE nging_user_role (id INTEGER PRIMARY KEY AUTOINCREMENT)`,
	}
	for _, stmt := range stmts {
		if err = db.Exec(stmt).Error; err != nil {
			t.Fatalf(`准备老库失败: %v (%s)`, err, stmt)
		}
	}
	if err = Migrate(db); err != nil {
		t.Fatalf(`老库迁移失败: %v`, err)
	}
	if !db.Migrator().HasTable(`gopanel_user`) || db.Migrator().HasTable(`nging_user`) {
		t.Fatal(`nging_user 应重命名为 gopanel_user`)
	}
	if !db.Migrator().HasTable(`gopanel_kv`) || db.Migrator().HasTable(`nging_kv`) {
		t.Fatal(`nging_kv 应重命名为 gopanel_kv`)
	}
	if db.Migrator().HasColumn(`gopanel_user`, `role_ids`) {
		t.Fatal(`gopanel_user.role_ids 旧列应被删除`)
	}
	for _, table := range []string{`nging_config`, `nging_user_role`} {
		if db.Migrator().HasTable(table) {
			t.Fatalf(`历史表 %s 应被清理`, table)
		}
	}
	if err = db.Table(`gopanel_user`).Create(map[string]any{`username`: `admin`}).Error; err != nil {
		t.Fatalf(`清理 role_ids 后应能直接插入用户: %v`, err)
	}
}
