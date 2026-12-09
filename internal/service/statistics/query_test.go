// query_test.go 只读聚合的补测：趋势补 0、天数兜底与标识排序。
//
// 建库/迁移与上报口径复用 ingest_test.go 的 newTestService；
// Trend 的按天聚合走真实 SQLite（与统计端生产行为同一路径）。
package statistics

import (
	"strings"
	"testing"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
)

// TestTrendFillsMissingDays 不足天数的位置补 0，总数与请求天数一致。
func TestTrendFillsMissingDays(t *testing.T) {
	svc := newTestService(t)
	// 今天上报一台实例：趋势里应恰好有一个非零点且落在最后一天
	req := &statdata.ReportRequest{
		InstallID: `trend-0001`, Version: `1.0.0`, Channel: `stable`,
		OS: `linux`, Arch: `amd64`,
	}
	if _, err := svc.Ingest(req, `127.0.0.1`); err != nil {
		t.Fatalf("上报失败: %v", err)
	}
	points, err := svc.Trend(7)
	if err != nil {
		t.Fatalf("取趋势失败: %v", err)
	}
	if len(points) != 7 {
		t.Fatalf("趋势应返回 7 个点，实际 %d", len(points))
	}
	total := int64(0)
	lastNonZero := -1
	for i, p := range points {
		if p.Installs < 0 {
			t.Fatalf("安装数不应为负: %+v", p)
		}
		total += p.Installs
		if p.Installs > 0 {
			lastNonZero = i
		}
	}
	if total != 1 || lastNonZero != 6 {
		t.Fatalf("应恰好 1 次安装且落在最后一天（今天）: total=%d lastNonZero=%d", total, lastNonZero)
	}
	// 日期应连续且最后一天是今天（天数少时不足处全部补 0）
	if points[0].Date >= points[6].Date {
		t.Fatalf("趋势日期应升序: %s → %s", points[0].Date, points[6].Date)
	}
}

// TestTrendDaysBoundaries 天数兜底：非法值回落 30，超上限截到 100。
func TestTrendDaysBoundaries(t *testing.T) {
	svc := newTestService(t)
	for _, tc := range []struct{ days, want int }{{0, 30}, {-5, 30}, {200, 100}} {
		points, err := svc.Trend(tc.days)
		if err != nil {
			t.Fatalf("days=%d 取趋势失败: %v", tc.days, err)
		}
		if len(points) != tc.want {
			t.Fatalf("days=%d 应返回 %d 个点，实际 %d", tc.days, tc.want, len(points))
		}
	}
}

// TestSortAppsByIdent 标识排序：按计数降序、同计数保序、入参不被原地修改。
func TestSortAppsByIdent(t *testing.T) {
	idents := []string{`nginx`, `Redis`, `mysql`}
	counts := map[string]int64{`redis`: 5, `mysql`: 5, `nginx`: 1}
	got := SortAppsByIdent(idents, counts)
	if strings.Compare(got[0], `Redis`) != 0 || strings.Compare(got[1], `mysql`) != 0 || strings.Compare(got[2], `nginx`) != 0 {
		t.Fatalf("排序结果不符: %+v", got)
	}
	// 入参保持原样（返回新切片）
	if strings.Compare(idents[0], `nginx`) != 0 || strings.Compare(idents[1], `Redis`) != 0 {
		t.Fatalf("入参不应被原地排序: %+v", idents)
	}
	// 大小写按统计端口径归一后比较
	got = SortAppsByIdent([]string{`REDIS`, `nginx`}, map[string]int64{`redis`: 3})
	if strings.Compare(got[0], `REDIS`) != 0 || strings.Compare(got[1], `nginx`) != 0 {
		t.Fatalf("归一化计数排序不符: %+v", got)
	}
}

// TestPagedRanks 分页排行：总数为聚合组数、页参兜底、翻页完整遍历。
func TestPagedRanks(t *testing.T) {
	svc := newTestService(t)
	// 造 3 个版本 / 2 个架构 / 2 个应用的实例
	seed := []statdata.ReportRequest{
		{InstallID: `page-0001`, Version: `1.0.0`, Channel: `stable`, OS: `linux`, Arch: `amd64`, Apps: []statdata.ReportApp{{Ident: `nginx`, Name: `Nginx`, RepoKey: `official`, Version: `1.25`}}},
		{InstallID: `page-0002`, Version: `1.1.0`, Channel: `stable`, OS: `linux`, Arch: `amd64`, Apps: []statdata.ReportApp{{Ident: `nginx`, Name: `Nginx`, RepoKey: `official`, Version: `1.27`}}},
		{InstallID: `page-0003`, Version: `1.2.0`, Channel: `dev`, OS: `linux`, Arch: `arm64`, Apps: []statdata.ReportApp{{Ident: `redis`, Name: `Redis`, RepoKey: `official`, Version: `7.2`}}},
	}
	for i := range seed {
		if _, err := svc.Ingest(&seed[i], `127.0.0.1`); err != nil {
			t.Fatalf("上报失败: %v", err)
		}
	}

	// 非法页参兜底：page<=0 → 1，page_size<=0 → 10，超过上限 → 100
	page := mustPaged(t, func() (statdata.RankPage[*statdata.VersionRank], error) {
		return svc.PagedVersions(0, 0)
	})
	if page.Page != 1 || page.PageSize != 10 {
		t.Fatalf("页参兜底失败: %+v", page)
	}
	if page.Total != 3 {
		t.Fatalf("版本总组数应为 3（按 version+channel 分组）: %d", page.Total)
	}
	if len(page.List) != 3 {
		t.Fatalf("第一页应包含全部 3 组: %d", len(page.List))
	}

	pageSizeOver := mustPaged(t, func() (statdata.RankPage[*statdata.VersionRank], error) {
		return svc.PagedVersions(1, 500)
	})
	if pageSizeOver.PageSize != 100 {
		t.Fatalf("page_size 超上限应收敛到 100: %d", pageSizeOver.PageSize)
	}

	apps := mustPaged(t, func() (statdata.RankPage[*statdata.AppRank], error) {
		return svc.PagedApps(1, 10)
	})
	if apps.Total != 2 || len(apps.List) != 2 {
		t.Fatalf("应用分页异常: total=%d len=%d", apps.Total, len(apps.List))
	}
	if strings.Compare(apps.List[0].Ident, `nginx`) != 0 || apps.List[0].Installs != 2 {
		t.Fatalf("应用排行排序异常: %+v", apps.List[0])
	}

	archs := mustPaged(t, func() (statdata.RankPage[*statdata.ArchRank], error) {
		return svc.PagedArchs(1, 10)
	})
	if archs.Total != 2 || strings.Compare(archs.List[0].Arch, `amd64`) != 0 {
		t.Fatalf("架构分页异常: %+v", archs)
	}

	// 翻页完整遍历：同尺寸两页（size=2）合并应恰好覆盖全部 3 组且无重复
	page1 := mustPaged(t, func() (statdata.RankPage[*statdata.VersionRank], error) {
		return svc.PagedVersions(1, 2)
	})
	page2 := mustPaged(t, func() (statdata.RankPage[*statdata.VersionRank], error) {
		return svc.PagedVersions(2, 2)
	})
	if len(page1.List) != 2 || len(page2.List) != 1 {
		t.Fatalf("翻页条数异常: p1=%d p2=%d", len(page1.List), len(page2.List))
	}
	seen := map[string]bool{}
	for _, item := range append(append([]*statdata.VersionRank{}, page1.List...), page2.List...) {
		key := item.Version + `/` + item.Channel
		if seen[key] {
			t.Fatalf("翻页出现重复组: %s", key)
		}
		seen[key] = true
	}
	if len(seen) != 3 {
		t.Fatalf("两页合并应覆盖全部 3 组: %d", len(seen))
	}
}

// mustPaged 泛型分页调用的小包装（错误统一处理）。
func mustPaged[T any](t *testing.T, call func() (statdata.RankPage[T], error)) statdata.RankPage[T] {
	t.Helper()
	page, err := call()
	if err != nil {
		t.Fatalf("分页查询失败: %v", err)
	}
	return page
}
