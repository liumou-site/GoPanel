package user

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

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

func TestFounderLifecycle(t *testing.T) {
	newTestEnv(t)
	repo := New()

	if any, _ := repo.AnyExists(); any {
		t.Fatal("初始不应存在用户")
	}
	if found, _ := repo.FounderExists("admin"); found {
		t.Fatal("初始不应存在 founder")
	}

	if err := repo.CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("创建 founder 失败: %v", err)
	}
	if any, _ := repo.AnyExists(); !any {
		t.Fatal("创建后应存在用户")
	}
	if found, _ := repo.FounderExists("admin"); !found {
		t.Fatal("创建后应存在 founder")
	}

	u, err := repo.GetByUsername("admin")
	if err != nil {
		t.Fatalf("按用户名查询失败: %v", err)
	}
	if u == nil || strings.Compare(u.Username, "admin") != 0 {
		t.Fatalf("用户信息异常: %+v", u)
	}
	if !repo.CheckPassword(u, "admin123") {
		t.Fatal("正确密码应校验通过")
	}
	if repo.CheckPassword(u, "wrong-password") {
		t.Fatal("错误密码不应通过")
	}
}

// TestCreateFounderRejectsSecond 已存在用户后再建创始人（即使换用户名）必须被拒绝且不落库。
func TestCreateFounderRejectsSecond(t *testing.T) {
	newTestEnv(t)
	repo := New()
	if err := repo.CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("首次创建 founder 失败: %v", err)
	}
	if err := repo.CreateFounder("other", "admin123"); !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("已安装后再建创始人应返回 ErrAlreadyInstalled，实际: %v", err)
	}
	if _, err := repo.GetByUsername("other"); err == nil {
		t.Fatal("被拒绝的用户不应落库")
	}
}
