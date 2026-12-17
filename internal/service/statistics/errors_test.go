// errors_test.go 错误链路：数据库不可用时错误必须带「哪一步失败」。
//
// 统计端没有管理员界面，排障只能看日志与响应；返回裸驱动错误
// （`sql: database is closed`）无法判断是读实例记录、写应用清单还是聚合查询挂了，
// 因此服务层统一用 `fmt.Errorf("...失败: %w")` 补充操作上下文。
package statistics

import (
	"path/filepath"
	"strings"
	"testing"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newBrokenService 建库后立刻关闭连接：任何查询 / 写入都会失败，用于覆盖错误分支。
func newBrokenService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "broken.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if sqlDB, cerr := db.DB(); cerr == nil {
		if err := sqlDB.Close(); err != nil {
			t.Fatalf("关闭数据库失败: %v", err)
		}
	}
	return New()
}

// TestIngestErrorCarriesStep 上报失败带操作上下文（读取 / 写入 / 同步清单）。
func TestIngestErrorCarriesStep(t *testing.T) {
	svc := newBrokenService(t)
	_, err := svc.Ingest(&statdata.ReportRequest{InstallID: `broken-0001`, Version: `1.0.0`}, `10.0.0.1`)
	if err == nil {
		t.Fatal("数据库不可用时应返回错误")
	}
	if !strings.Contains(err.Error(), `读取实例记录失败`) {
		t.Fatalf("错误应带操作上下文，实际 %q", err.Error())
	}
}

// TestQueryErrorsCarryOperation 各只读聚合失败都带自己的操作名。
func TestQueryErrorsCarryOperation(t *testing.T) {
	svc := newBrokenService(t)
	cases := []struct {
		name string
		call func() error
		want string
	}{
		{`概览`, func() error { _, err := svc.Overview(); return err }, `汇总安装计数失败`},
		{`版本分布`, func() error { _, err := svc.PagedVersions(1, 10); return err }, `查询版本分布失败`},
		{`架构分布`, func() error { _, err := svc.PagedArchs(1, 10); return err }, `查询架构分布失败`},
		{`应用排行`, func() error { _, err := svc.PagedApps(1, 10); return err }, `查询应用排行失败`},
		{`新增趋势`, func() error { _, err := svc.Trend(0); return err }, `查询新增趋势失败`},
		{`安装次数`, func() error { _, err := svc.AppInstallCounts([]string{`redis`}); return err }, `查询应用安装次数失败`},
		{`仓库指标`, func() error { _, err := svc.RepoStats(7); return err }, `查询仓库最新指标失败`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.call()
			if err == nil {
				t.Fatal("数据库不可用时应返回错误")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("错误应包含 %q，实际 %q", c.want, err.Error())
			}
		})
	}
}

// TestAppInstallCountsSkipsEmptyIdent 全空标识直接返回空结果（不查库、不报错）。
func TestAppInstallCountsSkipsEmptyIdent(t *testing.T) {
	svc := newBrokenService(t) // 库不可用：只要不返回错误，就证明没有查库
	counts, err := svc.AppInstallCounts([]string{``, `  `})
	if err != nil {
		t.Fatalf("空标识不应查库: %v", err)
	}
	if len(counts) != 0 {
		t.Fatalf("空标识应返回空结果，实际 %v", counts)
	}
}
