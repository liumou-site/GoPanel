package app

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/user"
	setupsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/setup"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// ---------- -rp 参数解析 ----------

func TestParseArgsResetPassword(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want cliOptions
	}{
		{"裸 -rp", []string{"-rp"}, cliOptions{resetPW: true}},
		{"裸 --rp", []string{"--rp"}, cliOptions{resetPW: true}},
		{"指定新密码", []string{"-rp=NewPass123"}, cliOptions{resetPW: true, resetPWValue: "NewPass123"}},
		{"长名指定新密码", []string{"-reset-password=NewPass123"}, cliOptions{resetPW: true, resetPWValue: "NewPass123"}},
		{"用户名加密码", []string{"-rp=admin:NewPass123"}, cliOptions{resetPW: true, resetPWValue: "admin:NewPass123"}},
		{"布尔值视为裸参数", []string{"-rp=on"}, cliOptions{resetPW: true}},
		{"其他参数不受影响", []string{"-c=a.toml", "-rp"}, cliOptions{config: "a.toml", resetPW: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}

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
		if user != c.wantUser || pass != c.wantPassword {
			t.Errorf("splitPasswordSpec(%q) = (%q, %q), want (%q, %q)", c.spec, user, pass, c.wantUser, c.wantPassword)
		}
	}
}

func TestPasswordOptionsOf(t *testing.T) {
	t.Run("命令行值优先", func(t *testing.T) {
		t.Setenv("GOPANEL_RESET_PASSWORD", "FromEnv123a")
		got := passwordOptionsOf(cliOptions{resetPW: true, resetPWValue: "FromCLI123a"})
		if got.spec != "FromCLI123a" {
			t.Fatalf("spec = %q, want FromCLI123a", got.spec)
		}
	})
	t.Run("环境变量兜底", func(t *testing.T) {
		t.Setenv("GOPANEL_RESET_PASSWORD", "FromEnv123a")
		got := passwordOptionsOf(cliOptions{resetPW: true})
		if got.spec != "FromEnv123a" {
			t.Fatalf("spec = %q, want FromEnv123a", got.spec)
		}
	})
	t.Run("环境变量为布尔值时随机生成", func(t *testing.T) {
		t.Setenv("GOPANEL_RESET_PASSWORD", "1")
		got := passwordOptionsOf(cliOptions{})
		if got.spec != "" {
			t.Fatalf("spec = %q, want 空（随机）", got.spec)
		}
	})
	t.Run("无任何来源", func(t *testing.T) {
		t.Setenv("GOPANEL_RESET_PASSWORD", "")
		got := passwordOptionsOf(cliOptions{})
		if got.spec != "" {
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

	// 4. 用户不存在时给出提示且不报错退出
	if code := runPassword(cfg, passwordOptions{spec: "ghost:Ghost12345a"}); code != 0 {
		t.Fatalf("用户不存在应提示并以 0 退出，退出码 %d", code)
	}
	restoreDefault()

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
