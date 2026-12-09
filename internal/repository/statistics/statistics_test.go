package statistics

import (
	"path/filepath"
	"strings"
	"testing"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "statistics.db")})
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

func TestInstallationRepo(t *testing.T) {
	newTestEnv(t)
	repo := New()

	inst := &statdata.Installation{
		InstallID: "inst-1", AppKey: "gopanel", Version: "1.0.0", Channel: "stable",
		OS: "linux", Arch: "amd64", Package: "free",
		InstallCount: 1, AppCount: 2, LastIP: "10.0.0.1", LastSeen: 2000, FirstAt: 1000,
	}
	if err := repo.CreateInstallation(inst); err != nil {
		t.Fatalf("CreateInstallation 失败: %v", err)
	}
	if inst.Id == 0 || inst.Created == 0 {
		t.Fatalf("CreateInstallation 未回填主键/时间戳: %+v", inst)
	}

	// GetInstallation：命中与未命中
	got, err := repo.GetInstallation("inst-1")
	if err != nil || got == nil || strings.Compare(got.Arch, "amd64") != 0 {
		t.Fatalf("GetInstallation 异常: %v %+v", err, got)
	}
	if missing, err := repo.GetInstallation("none"); err != nil || missing != nil {
		t.Fatalf("不存在应返回 (nil,nil): %v %+v", err, missing)
	}

	// UpdateInstallation
	got.Version = "1.1.0"
	got.UpgradeCount = 1
	got.LastSeen = 3000
	if err := repo.UpdateInstallation(got); err != nil {
		t.Fatalf("UpdateInstallation 失败: %v", err)
	}
	got, _ = repo.GetInstallation("inst-1")
	if strings.Compare(got.Version, "1.1.0") != 0 || got.UpgradeCount != 1 || got.LastSeen != 3000 {
		t.Fatalf("UpdateInstallation 未生效: %+v", got)
	}

	// 计数与汇总
	if n, err := repo.CountInstallations(); err != nil || n != 1 {
		t.Fatalf("CountInstallations 异常: %d %v", n, err)
	}
	sum, err := repo.SumInstallations()
	if err != nil || sum.Installs != 1 || sum.Upgrades != 1 || sum.Apps != 2 {
		t.Fatalf("SumInstallations 异常: %+v %v", sum, err)
	}
	if n, err := repo.CountActiveInstallations(2500); err != nil || n != 1 {
		t.Fatalf("CountActiveInstallations 异常: %d %v", n, err)
	}
	if n, err := repo.CountActiveInstallations(9999); err != nil || n != 0 {
		t.Fatalf("CountActiveInstallations(未来) 应为 0: %d %v", n, err)
	}

	// Trend
	trend, err := repo.Trend(0)
	if err != nil || len(trend) != 1 || trend[0] != 1000 {
		t.Fatalf("Trend 异常: %v %v", trend, err)
	}
}

func TestAppInstallRepo(t *testing.T) {
	newTestEnv(t)
	repo := New()

	rows := []*statdata.AppInstall{
		{AppIdent: "nginx", AppName: "Nginx", RepoKey: "official", Version: "1.25", InstallID: "inst-1", Installed: 100, Updated: 1000},
		{AppIdent: "redis", AppName: "Redis", RepoKey: "official", Version: "7.2", InstallID: "inst-1", Installed: 200, Updated: 1000},
	}
	if err := repo.UpsertAppInstall(rows); err != nil {
		t.Fatalf("UpsertAppInstall 失败: %v", err)
	}

	// 幂等：同 (app_ident, install_id) 只有一行，且版本被更新
	rows[0].Version = "1.27"
	rows[0].Updated = 2000
	if err := repo.UpsertAppInstall(rows[:1]); err != nil {
		t.Fatalf("UpsertAppInstall(幂等) 失败: %v", err)
	}
	if got, err := repo.AppInstalls([]string{"nginx", "redis"}); err != nil || got["nginx"] != 1 || got["redis"] != 1 {
		t.Fatalf("幂等 upsert 后行数不变: %+v %v", got, err)
	}

	// DeleteAppInstallExcept：保留 nginx，删除 redis
	if err := repo.DeleteAppInstallExcept("inst-1", []string{"nginx"}); err != nil {
		t.Fatalf("DeleteAppInstallExcept 失败: %v", err)
	}
	if got, err := repo.AppInstalls([]string{"nginx", "redis"}); err != nil || got["nginx"] != 1 || got["redis"] != 0 {
		t.Fatalf("AppInstalls 异常: %+v %v", got, err)
	}

	// 空入参直接返回空 map
	if got, err := repo.AppInstalls(nil); err != nil || len(got) != 0 {
		t.Fatalf("AppInstalls(空) 异常: %+v %v", got, err)
	}

	// UpsertAppInstall 空入参不报错
	if err := repo.UpsertAppInstall(nil); err != nil {
		t.Fatalf("UpsertAppInstall(空) 失败: %v", err)
	}
}

func TestRankQueries(t *testing.T) {
	newTestEnv(t)
	repo := New()

	// 两台实例：版本 / 架构分布
	for _, inst := range []*statdata.Installation{
		{InstallID: "a", Version: "1.0.0", Channel: "stable", Arch: "amd64", LastSeen: 100, FirstAt: 100},
		{InstallID: "b", Version: "1.1.0", Channel: "dev", Arch: "arm64", LastSeen: 100, FirstAt: 100},
	} {
		if err := repo.CreateInstallation(inst); err != nil {
			t.Fatalf("CreateInstallation 失败: %v", err)
		}
	}
	apps := []*statdata.AppInstall{
		{AppIdent: "nginx", AppName: "Nginx", RepoKey: "official", Version: "1.25", InstallID: "a", Updated: 500},
		{AppIdent: "nginx", AppName: "Nginx", RepoKey: "official", Version: "1.27", InstallID: "b", Updated: 500},
		{AppIdent: "redis", AppName: "Redis", RepoKey: "official", Version: "7.2", InstallID: "a", Updated: 100},
	}
	if err := repo.UpsertAppInstall(apps); err != nil {
		t.Fatalf("UpsertAppInstall 失败: %v", err)
	}

	versions, totalV, err := repo.PageVersions(1, 10)
	if err != nil || len(versions) != 2 || totalV != 2 {
		t.Fatalf("PageVersions 异常: %d %d %v", len(versions), totalV, err)
	}
	if strings.Compare(versions[0].Version, "1.1.0") != 0 || versions[0].Instances != 1 {
		t.Fatalf("PageVersions 排序异常: %+v", versions[0])
	}

	archs, totalA, err := repo.PageArchs(1, 10)
	if err != nil || len(archs) != 2 || totalA != 2 || strings.Compare(archs[0].Arch, "amd64") != 0 {
		t.Fatalf("PageArchs 异常: %+v %d %v", archs, totalA, err)
	}

	topApps, totalApps, err := repo.PageApps(1, 10)
	if err != nil || len(topApps) != 2 || totalApps != 2 {
		t.Fatalf("PageApps 异常: %d %d %v", len(topApps), totalApps, err)
	}
	if strings.Compare(topApps[0].Ident, "nginx") != 0 || topApps[0].Installs != 2 || strings.Compare(topApps[0].LatestVersion, "1.27") != 0 {
		t.Fatalf("PageApps 排行异常: %+v", topApps[0])
	}
}
