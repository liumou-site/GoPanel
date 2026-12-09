package user

import (
	"path/filepath"
	"strings"
	"testing"

	userrepo "cnb.cool/liumou178/GoPanel/internal/repository/user"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "user.db")})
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

func TestUserService(t *testing.T) {
	newTestEnv(t)
	repo := userrepo.New()
	if err := repo.CreateFounder("admin", "old-pass-123"); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	svc := New(repo)

	// Info
	info, err := svc.Info("admin")
	if err != nil {
		t.Fatalf("Info 失败: %v", err)
	}
	if strings.Compare(info.Username, "admin") != 0 || info.ID == 0 || strings.Compare(info.Name, "admin") != 0 {
		t.Fatalf("Info 内容异常: %+v", info)
	}
	// 用户不存在
	if _, err := svc.Info("ghost"); err != ErrNotFound {
		t.Fatalf("Info(不存在) 应返回 ErrNotFound, got %v", err)
	}

	// ChangePassword：参数前置校验
	if err := svc.ChangePassword("admin", "old-pass-123", "123"); err != ErrPasswordTooShort {
		t.Fatalf("短密码应返回 ErrPasswordTooShort, got %v", err)
	}
	if err := svc.ChangePassword("admin", "old-pass-123", "old-pass-123"); err != ErrPasswordSame {
		t.Fatalf("同密码应返回 ErrPasswordSame, got %v", err)
	}
	if err := svc.ChangePassword("ghost", "", "new-pass-456"); err != ErrNotFound {
		t.Fatalf("用户不存在应返回 ErrNotFound, got %v", err)
	}
	if err := svc.ChangePassword("admin", "wrong", "new-pass-456"); err != ErrInvalidPassword {
		t.Fatalf("原密码错误应返回 ErrInvalidPassword, got %v", err)
	}

	// ChangePassword：成功路径
	if err := svc.ChangePassword("admin", "old-pass-123", "new-pass-456"); err != nil {
		t.Fatalf("改密失败: %v", err)
	}
	u, err := repo.GetByUsername("admin")
	if err != nil || !repo.CheckPassword(u, "new-pass-456") {
		t.Fatalf("新密码校验失败: %v", err)
	}
	if repo.CheckPassword(u, "old-pass-123") {
		t.Fatalf("旧密码应已失效")
	}

	// Repo 单例复用
	if svc.Repo() != repo {
		t.Fatalf("Repo() 应返回装配时注入的同一实例")
	}
}
