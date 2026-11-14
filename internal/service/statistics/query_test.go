// query_test.go 只读聚合的补测：趋势补 0、天数兜底与标识排序。
//
// 建库/迁移与上报口径复用 ingest_test.go 的 newTestService；
// Trend 的按天聚合走真实 SQLite（与统计端生产行为同一路径）。
package statistics

import (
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
	if got[0] != `Redis` || got[1] != `mysql` || got[2] != `nginx` {
		t.Fatalf("排序结果不符: %+v", got)
	}
	// 入参保持原样（返回新切片）
	if idents[0] != `nginx` || idents[1] != `Redis` {
		t.Fatalf("入参不应被原地排序: %+v", idents)
	}
	// 大小写按统计端口径归一后比较
	got = SortAppsByIdent([]string{`REDIS`, `nginx`}, map[string]int64{`redis`: 3})
	if got[0] != `REDIS` || got[1] != `nginx` {
		t.Fatalf("归一化计数排序不符: %+v", got)
	}
}
