// ingest_test.go 上报聚合口径：安装 / 升级 / 心跳幂等与事件判定。
package statistics

import (
	"path/filepath"
	"strings"
	"testing"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newTestService 建库 + 迁移，返回统计服务。
func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "stat.db")})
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
	return New()
}

// TestIngestInstallUpgradeHeartbeat 覆盖三类事件的判定与计数口径。
func TestIngestInstallUpgradeHeartbeat(t *testing.T) {
	svc := newTestService(t)
	req := &statdata.ReportRequest{
		InstallID: "inst-0001", Version: "1.0.0", Channel: "stable",
		OS: "linux", Arch: "amd64", Package: "free",
		Apps: []statdata.ReportApp{{Ident: "Redis", Name: "Redis", Version: "7.2"}},
	}
	// 首次上报 = 安装事件
	first, err := svc.Ingest(req, "127.0.0.1")
	if err != nil {
		t.Fatalf("首次上报失败: %v", err)
	}
	if strings.Compare(first.Event, statdata.EventInstall) != 0 {
		t.Fatalf("首次上报应判定为安装事件，实际 %s", first.Event)
	}
	// 同版本重复上报 = 心跳（安装次数不能被刷高）
	again, err := svc.Ingest(req, "127.0.0.1")
	if err != nil {
		t.Fatalf("重复上报失败: %v", err)
	}
	if strings.Compare(again.Event, statdata.EventHeartbeat) != 0 {
		t.Fatalf("同版本重复上报应为心跳，实际 %s", again.Event)
	}
	overview, err := svc.Overview()
	if err != nil {
		t.Fatalf("取概览失败: %v", err)
	}
	if overview.TotalInstalls != 1 || overview.TotalInstances != 1 {
		t.Fatalf("安装次数应保持 1，实际 installs=%d instances=%d",
			overview.TotalInstalls, overview.TotalInstances)
	}
	// 版本变化 = 升级事件
	req.Version = "1.1.0"
	upgraded, err := svc.Ingest(req, "127.0.0.1")
	if err != nil {
		t.Fatalf("升级上报失败: %v", err)
	}
	if strings.Compare(upgraded.Event, statdata.EventUpgrade) != 0 {
		t.Fatalf("版本变化应判定为升级事件，实际 %s", upgraded.Event)
	}
	overview, _ = svc.Overview()
	if overview.TotalUpgrades != 1 {
		t.Fatalf("升级次数应为 1，实际 %d", overview.TotalUpgrades)
	}
}

// TestIngestUpgradeFailedCounted 升级失败单独计数。
func TestIngestUpgradeFailedCounted(t *testing.T) {
	svc := newTestService(t)
	base := &statdata.ReportRequest{InstallID: "inst-0002", Version: "2.0.0", Arch: "arm64"}
	if _, err := svc.Ingest(base, ""); err != nil {
		t.Fatalf("首次上报失败: %v", err)
	}
	failed := &statdata.ReportRequest{
		InstallID: "inst-0002", Version: "2.1.0", Arch: "arm64", UpgradeFailed: true,
	}
	if _, err := svc.Ingest(failed, ""); err != nil {
		t.Fatalf("升级失败上报失败: %v", err)
	}
	overview, _ := svc.Overview()
	if overview.UpgradeFailed != 1 {
		t.Fatalf("升级失败次数应为 1，实际 %d", overview.UpgradeFailed)
	}
}

// TestIngestAppsReplacedOnUninstall 应用清单按「当前状态」覆盖：卸载后排行要跟着降。
func TestIngestAppsReplacedOnUninstall(t *testing.T) {
	svc := newTestService(t)
	first := &statdata.ReportRequest{
		InstallID: "inst-0003", Version: "1.0.0",
		Apps: []statdata.ReportApp{
			{Ident: "redis", Name: "Redis"},
			{Ident: "mysql", Name: "MySQL"},
		},
	}
	if _, err := svc.Ingest(first, ""); err != nil {
		t.Fatalf("首次上报失败: %v", err)
	}
	ranks, err := svc.PagedApps(1, 10)
	if err != nil {
		t.Fatalf("取应用排行失败: %v", err)
	}
	if ranks.Total != 2 {
		t.Fatalf("应有 2 个应用，实际 %d", ranks.Total)
	}
	// 卸载 mysql：只上报 redis，mysql 的行应被删除
	if _, err := svc.Ingest(&statdata.ReportRequest{
		InstallID: "inst-0003", Version: "1.0.0",
		Apps: []statdata.ReportApp{{Ident: "redis", Name: "Redis"}},
	}, ""); err != nil {
		t.Fatalf("第二次上报失败: %v", err)
	}
	ranks, _ = svc.PagedApps(1, 10)
	if ranks.Total != 1 || strings.Compare(ranks.List[0].Ident, "redis") != 0 {
		t.Fatalf("卸载后应只剩 redis，实际 %+v", ranks.List)
	}
	counts, err := svc.AppInstallCounts([]string{"REDIS", "mysql"})
	if err != nil {
		t.Fatalf("批量计数失败: %v", err)
	}
	if counts["redis"] != 1 || counts["mysql"] != 0 {
		t.Fatalf("批量计数口径不对: %+v", counts)
	}
}

// TestIngestRequiresInstallID 缺少安装 ID 直接拒收（没有幂等键就不能落库）。
func TestIngestRequiresInstallID(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.Ingest(&statdata.ReportRequest{}, ""); err == nil {
		t.Fatal("缺少安装 ID 时应返回错误")
	}
}
