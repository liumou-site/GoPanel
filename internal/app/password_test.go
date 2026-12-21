package app

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	setupsvc "cnb.cool/liumou178/GoPanel/internal/service/setup"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// ---------- 取值拆分与环境变量合并 ----------

func TestSplitPasswordSpec(t *testing.T) {
	cases := []struct {
		spec         string
		wantUser     string
		wantPassword string
	}{
		{"", "", ""},
		{"NewPass123", "", "NewPass123"},
		{"admin:NewPass123", "admin", "NewPass123"},
		// 密码本身可含冒号：按第一个冒号拆分
		{"admin:New:Pass123", "admin", "New:Pass123"},
		// 冒号前为空时整体视为密码
		{":NewPass123", "", ":NewPass123"},
		{" admin : NewPass123 ", "admin", "NewPass123"},
	}
	for _, c := range cases {
		user, pass := splitPasswordSpec(c.spec)
		if strings.Compare(user, c.wantUser) != 0 || strings.Compare(pass, c.wantPassword) != 0 {
			t.Errorf("splitPasswordSpec(%q) = (%q, %q), want (%q, %q)", c.spec, user, pass, c.wantUser, c.wantPassword)
		}
	}
}

func TestPasswordOptionsOf(t *testing.T) {
	t.Run("命令行值优先", func(t *testing.T) {
		t.Setenv("GOPANEL_RESET_PASSWORD", "FromEnv123a")
		got := passwordOptionsOf(Options{ResetPW: true, ResetPWValue: "FromCLI123a"})
		if strings.Compare(got.spec, "FromCLI123a") != 0 {
			t.Fatalf("spec = %q, want FromCLI123a", got.spec)
		}
	})
	t.Run("环境变量兜底", func(t *testing.T) {
		t.Setenv("GOPANEL_RESET_PASSWORD", "FromEnv123a")
		got := passwordOptionsOf(Options{ResetPW: true})
		if strings.Compare(got.spec, "FromEnv123a") != 0 {
			t.Fatalf("spec = %q, want FromEnv123a", got.spec)
		}
	})
	t.Run("环境变量为布尔值时随机生成", func(t *testing.T) {
		t.Setenv("GOPANEL_RESET_PASSWORD", "1")
		got := passwordOptionsOf(Options{})
		if strings.Compare(got.spec, "") != 0 {
			t.Fatalf("spec = %q, want 空（随机）", got.spec)
		}
	})
	t.Run("无任何来源", func(t *testing.T) {
		t.Setenv("GOPANEL_RESET_PASSWORD", "")
		got := passwordOptionsOf(Options{})
		if strings.Compare(got.spec, "") != 0 {
			t.Fatalf("spec = %q, want 空（随机）", got.spec)
		}
	})
}

// ---------- 随机密码生成 ----------

func TestGenerateRandomPassword(t *testing.T) {
	validator := setupsvc.New(nil)
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		pw, err := generateRandomPassword()
		if err != nil {
			t.Fatalf("生成失败: %v", err)
		}
		if len(pw) != randomPasswordLen {
			t.Fatalf("长度 = %d, want %d", len(pw), randomPasswordLen)
		}
		if strings.ContainsAny(pw, "0O1lI") {
			t.Fatalf("含易混淆字符: %q", pw)
		}
		// 必须满足面板自身的密码强度规则（字母/数字/符号至少两类）
		if err := validator.ValidatePassword(pw); err != nil {
			t.Fatalf("随机密码 %q 未通过强度校验: %v", pw, err)
		}
		if seen[pw] {
			t.Fatalf("连续生成出现重复密码: %q", pw)
		}
		seen[pw] = true
	}
}

// 随机用户名必须通过安装向导同一套规则（长度 / 字符集），且连续不重复。
func TestRandomUsername(t *testing.T) {
	validator := setupsvc.New(nil)
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		name, err := randomUsername()
		if err != nil {
			t.Fatalf("生成失败: %v", err)
		}
		if err := validator.ValidateUsername(name); err != nil {
			t.Fatalf("随机用户名 %q 未通过校验: %v", name, err)
		}
		if seen[name] {
			t.Fatalf("连续生成出现重复用户名: %q", name)
		}
		seen[name] = true
	}
}

// ---------- 密码重置命令（sqlite 临时库端到端） ----------

func TestRunPasswordReset(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "panel.db")
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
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
	repo := user.New()
	if err := repo.CreateFounder("admin", "OldPass123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}
	cfg := &config.Config{DB: config.DB{Type: "sqlite", Database: dbPath}}
	// runPassword 结束时会关闭自己的句柄并把默认存储指向它，用例继续操作前恢复
	restoreDefault := func() { store.SetDefault(db) }

	// 1. 指定新密码：重置创始人（未指定用户名时取最早创建的用户）
	if code := runPassword(cfg, passwordOptions{spec: "NewPass123a"}); code != 0 {
		t.Fatalf("重置创始人密码应成功，退出码 %d", code)
	}
	restoreDefault()
	u, err := repo.GetByUsername("admin")
	if err != nil {
		t.Fatalf("查询用户失败: %v", err)
	}
	if repo.CheckPassword(u, "OldPass123") {
		t.Fatal("旧密码应立即失效")
	}
	if !repo.CheckPassword(u, "NewPass123a") {
		t.Fatal("新密码应生效")
	}

	// 2. 用户名:密码 形式重置指定用户
	if code := runPassword(cfg, passwordOptions{spec: "admin:Another123a"}); code != 0 {
		t.Fatalf("指定用户重置应成功，退出码 %d", code)
	}
	restoreDefault()
	u, _ = repo.GetByUsername("admin")
	if !repo.CheckPassword(u, "Another123a") {
		t.Fatal("指定用户的密码应生效")
	}

	// 3. 不满足强度规则的密码被拒绝，原密码保持不变
	if code := runPassword(cfg, passwordOptions{spec: "short"}); code != 0 {
		t.Fatalf("弱密码应以 0 退出并提示，退出码 %d", code)
	}
	restoreDefault()
	u, _ = repo.GetByUsername("admin")
	if !repo.CheckPassword(u, "Another123a") {
		t.Fatal("弱密码被拒绝后原密码应保持不变")
	}

	// 4. 指定用户不存在时创建该用户（初始化后用户被删的自愈路径），管理员不受影响
	if code := runPassword(cfg, passwordOptions{spec: "ghost:Ghost12345a"}); code != 0 {
		t.Fatalf("用户不存在应创建并以 0 退出，退出码 %d", code)
	}
	restoreDefault()
	ghost, err := repo.GetByUsername("ghost")
	if err != nil {
		t.Fatalf("应已创建用户 ghost: %v", err)
	}
	if !repo.CheckPassword(ghost, "Ghost12345a") {
		t.Fatal("创建的用户密码应生效")
	}
	u, _ = repo.GetByUsername("admin")
	if !repo.CheckPassword(u, "Another123a") {
		t.Fatal("创建新用户不应改动管理员密码")
	}

	// 5. 随机密码路径：重置后旧密码失效，且新密码可用（从输出验证略，
	//    生成器本身已单测覆盖强度与长度）
	if code := runPassword(cfg, passwordOptions{}); code != 0 {
		t.Fatalf("随机密码重置应成功，退出码 %d", code)
	}
	restoreDefault()
	u, _ = repo.GetByUsername("admin")
	if repo.CheckPassword(u, "Another123a") {
		t.Fatal("随机重置后旧密码应失效")
	}
}

// 用户被直接从数据库删除（面板已初始化、安装向导不再出现）时，
// -rp 随机创建一个管理员账号，保证排障出口始终可用。
func TestRunPasswordCreateWhenAllUsersDeleted(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "panel.db")
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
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
	repo := user.New()
	if err := repo.CreateFounder("admin", "OldPass123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}
	// 模拟「用户被直接从数据库删除」：清空用户与角色绑定
	dbx, err := store.GetDB()
	if err != nil {
		t.Fatalf("获取连接失败: %v", err)
	}
	for _, stmt := range []string{
		`DELETE FROM auth_user_role`,
		`DELETE FROM gopanel_user`,
	} {
		if err = dbx.Exec(stmt).Error; err != nil {
			t.Fatalf("清空失败 %s: %v", stmt, err)
		}
	}
	cfg := &config.Config{DB: config.DB{Type: "sqlite", Database: dbPath}}
	restoreDefault := func() { store.SetDefault(db) }

	if code := runPassword(cfg, passwordOptions{}); code != 0 {
		t.Fatalf("无任何用户时应随机创建管理员并以 0 退出，退出码 %d", code)
	}
	restoreDefault()

	var count int64
	if err = dbx.Model(&ngingdata.User{}).Count(&count).Error; err != nil {
		t.Fatalf("统计用户失败: %v", err)
	}
	if count != 1 {
		t.Fatalf("应恰好创建 1 个用户，实际 %d", count)
	}
	created, err := repo.FirstUser()
	if err != nil {
		t.Fatalf("查询创建的用户失败: %v", err)
	}
	if !strings.HasPrefix(created.Username, "admin-") || len(created.Username) != len("admin-")+8 {
		t.Fatalf("随机用户名格式不符: %q", created.Username)
	}
	// 创建的账号必须绑定 admin 角色，否则登录后被 Authz 拒绝
	var bindings int64
	if err = dbx.Table(`auth_user_role`).Where(`user_id = ?`, created.Id).Count(&bindings).Error; err != nil {
		t.Fatalf("查询角色绑定失败: %v", err)
	}
	if bindings == 0 {
		t.Fatal("随机创建的管理员应绑定 admin 角色")
	}
}
