package auth

import (
	"errors"
	"path/filepath"
	"testing"

	ngingdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nging"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/user"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// newTestEnv 建立 sqlite 临时库并完成迁移，返回登录服务与用户仓储。
func newTestEnv(t *testing.T) (*LoginService, *user.Repo) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "test.db")})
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
	users := user.New()
	return NewLogin(users), users
}

func TestLoginSuccess(t *testing.T) {
	svc, users := newTestEnv(t)
	if err := users.CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}
	u, err := svc.Login("admin", "admin123")
	if err != nil {
		t.Fatalf("登录应成功: %v", err)
	}
	if u.Username != "admin" {
		t.Fatalf("用户不匹配: %s", u.Username)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	svc, users := newTestEnv(t)
	if err := users.CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}
	if _, err := svc.Login("admin", "wrong"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("错误密码应返回 ErrUserNotFound: %v", err)
	}
	if _, err := svc.Login("nobody", "x"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("不存在用户应返回 ErrUserNotFound: %v", err)
	}
}

func TestLoginDisabled(t *testing.T) {
	svc, users := newTestEnv(t)
	if err := users.CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}
	db, err := store.GetDB()
	if err != nil {
		t.Fatalf("获取数据库失败: %v", err)
	}
	if err := db.Model(&ngingdata.User{}).Where("username", "admin").Update("disabled", "Y").Error; err != nil {
		t.Fatalf("禁用账号失败: %v", err)
	}
	if _, err := svc.Login("admin", "admin123"); !errors.Is(err, ErrUserDisabled) {
		t.Fatalf("禁用账号应返回 ErrUserDisabled: %v", err)
	}
}
