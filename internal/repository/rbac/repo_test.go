// repo_test.go RBAC 仓储：内置 admin 自愈与存量账号补绑。
package rbac

import (
	"path/filepath"
	"testing"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/config"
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
