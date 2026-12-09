package store_test

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func TestMigrateDropsLegacyTablesAndKeepsActiveUser(t *testing.T) {
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "legacy.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)

	legacy := []string{
		"nging_config", "nging_task", "nging_task_group", "nging_task_log",
		"nging_user_role", "nging_user_role_permission", "nging_user_oauth",
	}
	for _, table := range legacy {
		if err = db.Exec(`CREATE TABLE ` + table + ` (id INTEGER PRIMARY KEY)`).Error; err != nil {
			t.Fatalf("预建历史表 %s 失败: %v", table, err)
		}
	}
	// nging_user 是当前业务表：迁移不能误删，已有账号必须保留。
	if err = db.Migrator().CreateTable(&ngingdata.User{}); err != nil {
		t.Fatalf("预建 nging_user 失败: %v", err)
	}
	if err = db.Create(&ngingdata.User{Id: 1, Username: `keep`, Disabled: `N`, Online: `N`, Gender: `secret`}).Error; err != nil {
		t.Fatalf("写入存量用户失败: %v", err)
	}
	if err = store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	for _, table := range legacy {
		if db.Migrator().HasTable(table) {
			t.Errorf("历史表 %s 应已被清理", table)
		}
	}
	if !db.Migrator().HasTable(`nging_user`) {
		t.Fatal("当前业务表 nging_user 不应被删除")
	}
	var username string
	if err = db.Table(`nging_user`).Select(`username`).Where(`id = 1`).Scan(&username).Error; err != nil {
		t.Fatalf("读取存量用户失败: %v", err)
	}
	if strings.Compare(username, `keep`) != 0 {
		t.Fatalf("存量用户被破坏: %q", username)
	}
	for _, table := range []string{`auth_role`, `auth_role_permission`, `auth_user_role`} {
		if !db.Migrator().HasTable(table) {
			t.Errorf("RBAC 表 %s 应已创建", table)
		}
	}
}

func TestMigrateDropsLegacyUserRoleIDsColumn(t *testing.T) {
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "legacy-column.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)

	if err = db.Migrator().CreateTable(&ngingdata.User{}); err != nil {
		t.Fatalf("预建 nging_user 失败: %v", err)
	}
	// 模拟旧库：webcore 时代的逗号分隔角色列，NOT NULL 且无默认值。
	if err = db.Exec(`ALTER TABLE nging_user ADD COLUMN role_ids text NOT NULL DEFAULT ''`).Error; err != nil {
		t.Fatalf("添加历史列失败: %v", err)
	}
	if !db.Migrator().HasColumn(&ngingdata.User{}, `role_ids`) {
		t.Fatal("测试前置失败：role_ids 列应存在")
	}
	if err = store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if db.Migrator().HasColumn(&ngingdata.User{}, `role_ids`) {
		t.Fatal("历史列 nging_user.role_ids 应已被清理")
	}
	// 清理后当前模型写入必须正常，不能因旧库残留 NOT NULL 列失败。
	if err = db.Create(&ngingdata.User{Username: `new`, Disabled: `N`, Online: `N`, Gender: `secret`}).Error; err != nil {
		t.Fatalf("迁移后写入新用户失败: %v", err)
	}
}

// 迁移必须可重复执行：第二次没有旧表/旧列时不能报错，也不能破坏已建表。
func TestMigrateIsIdempotent(t *testing.T) {
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "migrate-idempotent.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	for i := 0; i < 2; i++ {
		if err = store.Migrate(db); err != nil {
			t.Fatalf("第 %d 次迁移失败: %v", i+1, err)
		}
	}
	if !db.Migrator().HasTable(`auth_role`) || !db.Migrator().HasTable(`nging_user`) {
		t.Fatal("重复迁移后核心表缺失")
	}
	if err = db.Create(&ngingdata.User{Username: `after`, Disabled: `N`, Online: `N`, Gender: `secret`}).Error; err != nil {
		t.Fatalf("重复迁移后写入用户失败: %v", err)
	}
}
