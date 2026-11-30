// repo_test.go RBAC 仓储：内置 admin 自愈与存量账号补绑。
package rbac

import (
	"path/filepath"
	"testing"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newRBACTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `rbac-repo.db`)})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf(`迁移失败: %v`, err)
	}
	return db
}

func TestEnsureAdminRoleIdempotent(t *testing.T) {
	db := newRBACTestDB(t)
	repo := New()
	first, err := repo.EnsureAdminRole()
	if err != nil {
		t.Fatalf(`首次创建 admin 角色失败: %v`, err)
	}
	second, err := repo.EnsureAdminRole()
	if err != nil {
		t.Fatalf(`再次确保 admin 角色失败: %v`, err)
	}
	if first.ID == 0 || second.ID != first.ID {
		t.Fatalf(`admin 角色应复用同一行: first=%d second=%d`, first.ID, second.ID)
	}
	var count int64
	if err := db.Model(&rbacdata.RolePermission{}).
		Where(`role_id = ? AND resource = ? AND action = ?`, first.ID, rbacdata.ResourceAll, rbacdata.ActionAll).
		Count(&count).Error; err != nil {
		t.Fatalf(`统计 admin 权限失败: %v`, err)
	}
	if count != 1 {
		t.Fatalf(`admin 通配权限应只有一条，实际 %d`, count)
	}
}

func TestAssignUnassignedUsersToAdmin(t *testing.T) {
	db := newRBACTestDB(t)
	for _, name := range []string{`u1`, `u2`} {
		if err := db.Create(&ngingdata.User{Username: name, Disabled: `N`, Online: `N`, Gender: `secret`}).Error; err != nil {
			t.Fatalf(`创建用户 %s 失败: %v`, name, err)
		}
	}
	repo := New()
	assigned, err := repo.AssignUnassignedUsersToAdmin()
	if err != nil {
		t.Fatalf(`补绑存量账号失败: %v`, err)
	}
	if assigned != 2 {
		t.Fatalf(`应补绑 2 个账号，实际 %d`, assigned)
	}
	var bindings int64
	if err := db.Model(&rbacdata.UserRole{}).Count(&bindings).Error; err != nil {
		t.Fatalf(`统计用户角色绑定失败: %v`, err)
	}
	if bindings != 2 {
		t.Fatalf(`应写入 2 条用户角色绑定，实际 %d`, bindings)
	}
	// 幂等：再次执行不应重复插入。
	assigned, err = repo.AssignUnassignedUsersToAdmin()
	if err != nil || assigned != 0 {
		t.Fatalf(`再次补绑应无新增: assigned=%d err=%v`, assigned, err)
	}
}
