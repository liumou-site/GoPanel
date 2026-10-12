package setup

import (
	"errors"
	"path/filepath"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/user"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "setup.db")})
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
	return New(user.New())
}

func TestValidateUsername(t *testing.T) {
	svc := newTestService(t)
	for _, ok := range []string{"admin", "admin-01", "admin.name", "user@example", "123"} {
		if err := svc.ValidateUsername(ok); err != nil {
			t.Errorf("用户名 %q 应通过: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "a b", "管理员;drop", "x\"y", "带 空格"} {
		if err := svc.ValidateUsername(bad); err == nil {
			t.Errorf("用户名 %q 应被拒绝", bad)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	svc := newTestService(t)
	for _, ok := range []string{"admin123", "Password1!", "abc!@#456"} {
		if err := svc.ValidatePassword(ok); err != nil {
			t.Errorf("密码 %q 应通过: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "short1", "12345678", "onlyletters", "abcdefgh"} {
		if err := svc.ValidatePassword(bad); err == nil {
			t.Errorf("密码 %q 应被拒绝", bad)
		}
	}
}

func TestInstallFlow(t *testing.T) {
	svc := newTestService(t)
	installed, err := svc.Installed()
	if err != nil || installed {
		t.Fatalf("初始应未安装: installed=%v err=%v", installed, err)
	}
	if err := svc.Install("admin", "admin123"); err != nil {
		t.Fatalf("安装失败: %v", err)
	}
	installed, err = svc.Installed()
	if err != nil || !installed {
		t.Fatalf("安装后应已安装: installed=%v err=%v", installed, err)
	}
	if err := svc.Install("admin", "admin456"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("重复用户名应返回 ErrUsernameTaken: %v", err)
	}
	// 不同用户名二次安装允许（如补建运维账号），但通常应经用户管理入口
	if err := svc.Install("ops2", "admin123"); err != nil {
		t.Fatalf("新建其他用户名应成功: %v", err)
	}
	if err := svc.Install("admin", "weak"); err == nil {
		t.Fatal("弱密码应被拒绝")
	}
}
