package aiasset

import (
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// 首页统计用的三个计数方法：平台数、账户数、按健康状态数账户。

func newCountTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "aiasset.db")})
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

// seedCountRows 造 2 个平台 + 3 个账户（1 ok / 1 failed / 1 无状态）+ 1 条孤儿状态行。
func seedCountRows(t *testing.T, repo *Repo) {
	t.Helper()
	for _, uuid := range []string{"p1", "p2"} {
		if err := repo.SavePlatform(&aiassetdata.Platform{Uuid: uuid, Key: uuid, Name: uuid}); err != nil {
			t.Fatalf("写入平台失败: %v", err)
		}
	}
	accounts := []*aiassetdata.Account{
		{Uuid: "a-ok", PlatformUuid: "p1", Name: "ok", Enabled: aiassetdata.EnabledOn},
		{Uuid: "a-bad", PlatformUuid: "p1", Name: "bad", Enabled: aiassetdata.EnabledOn},
		{Uuid: "a-new", PlatformUuid: "p2", Name: "new", Enabled: aiassetdata.EnabledOn},
	}
	for _, m := range accounts {
		if err := repo.SaveAccount(m); err != nil {
			t.Fatalf("写入账户失败: %v", err)
		}
	}
	statuses := []*aiassetdata.AccountStatus{
		{AccountUuid: "a-ok", HealthStatus: aiassetdata.HealthOK},
		{AccountUuid: "a-bad", HealthStatus: aiassetdata.HealthFailed},
		// 孤儿状态行：账户已删但状态行残留，不能被算进首页数字
		{AccountUuid: "a-deleted", HealthStatus: aiassetdata.HealthOK},
	}
	for _, m := range statuses {
		if err := repo.SaveStatus(m); err != nil {
			t.Fatalf("写入状态失败: %v", err)
		}
	}
}

func TestCountPlatforms(t *testing.T) {
	newCountTestEnv(t)
	repo := New()
	seedCountRows(t, repo)

	got, err := repo.CountPlatforms()
	if err != nil || got != 2 {
		t.Fatalf("CountPlatforms = %d, err=%v，期望 2", got, err)
	}
}

func TestCountAccounts(t *testing.T) {
	newCountTestEnv(t)
	repo := New()
	seedCountRows(t, repo)

	got, err := repo.CountAccounts()
	if err != nil || got != 3 {
		t.Fatalf("CountAccounts = %d, err=%v，期望 3", got, err)
	}
}

func TestCountAccountsByHealth(t *testing.T) {
	newCountTestEnv(t)
	repo := New()
	seedCountRows(t, repo)

	cases := []struct {
		health string
		want   int64
	}{
		{aiassetdata.HealthOK, 1},      // 孤儿状态行不计入
		{aiassetdata.HealthFailed, 1},  // 异常账户
		{aiassetdata.HealthUnknown, 0}, // 无状态行的账户不落任何状态
	}
	for _, c := range cases {
		got, err := repo.CountAccountsByHealth(c.health)
		if err != nil || got != c.want {
			t.Fatalf("CountAccountsByHealth(%s) = %d, err=%v，期望 %d", c.health, got, err, c.want)
		}
	}
}
