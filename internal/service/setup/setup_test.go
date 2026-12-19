package setup

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/store"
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
	if err := svc.Install("admin", "admin456"); !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("重复用户名应返回 ErrAlreadyInstalled: %v", err)
	}
	// 安全回归（SEC-01）：已安装后换一个新用户名也不允许再创建管理员账号
	if err := svc.Install("ops2", "admin123"); !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("已安装后新建其他用户名应返回 ErrAlreadyInstalled: %v", err)
	}
	if err := svc.Install("admin", "weak"); err == nil {
		t.Fatal("弱密码应被拒绝")
	}
}

// TestInstallConcurrent 并发首装只允许一个请求成功（其余必须被拒绝），
// 避免竞态下同时通过安装态检查产生多个 admin 账号。
func TestInstallConcurrent(t *testing.T) {
	svc := newTestService(t)
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	usernames := []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8"}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs[idx] = svc.Install(usernames[idx], "admin123")
		}(i)
	}
	wg.Wait()
	success := 0
	for _, err := range errs {
		if err == nil {
			success++
			continue
		}
		if !errors.Is(err, ErrAlreadyInstalled) {
			t.Fatalf("并发安装失败原因应为 ErrAlreadyInstalled，实际: %v", err)
		}
	}
	if success != 1 {
		t.Fatalf("并发安装应恰好成功 1 次，实际成功 %d 次", success)
	}
	if installed, err := svc.Installed(); err != nil || !installed {
		t.Fatalf("并发安装后应处于已安装状态: installed=%v err=%v", installed, err)
	}
}
