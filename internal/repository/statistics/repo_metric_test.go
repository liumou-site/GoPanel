package statistics

import (
	"strings"
	"testing"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
)

// TestRepoMetricRepo 仓库指标快照：同日 upsert 幂等、最新 / 区间 / 基线查询。
func TestRepoMetricRepo(t *testing.T) {
	newTestEnv(t)
	repo := New()

	first := &statdata.RepoMetric{Platform: `cnb`, Repo: `a/b`, Date: `2026-01-01`, Stars: 3, Forks: 1, Commits: 10, Updated: 100}
	if err := repo.UpsertRepoMetric(first); err != nil {
		t.Fatalf("UpsertRepoMetric 失败: %v", err)
	}
	// 同 (platform, repo, date) 再写一次：更新数值而不是新增行
	second := &statdata.RepoMetric{Platform: `cnb`, Repo: `a/b`, Date: `2026-01-01`, Stars: 5, Forks: 2, Commits: 12, Updated: 200}
	if err := repo.UpsertRepoMetric(second); err != nil {
		t.Fatalf("UpsertRepoMetric(幂等) 失败: %v", err)
	}
	latest, err := repo.LatestRepoMetric(`cnb`, `a/b`)
	if err != nil || latest == nil || latest.Stars != 5 || latest.Forks != 2 || latest.Commits != 12 || latest.Updated != 200 {
		t.Fatalf("LatestRepoMetric 异常: %+v %v", latest, err)
	}
	if missing, err := repo.LatestRepoMetric(`github`, `x/y`); err != nil || missing != nil {
		t.Fatalf("不存在应返回 (nil,nil): %v %+v", err, missing)
	}

	// 追加更晚日期：最新值切换，区间查询与基线查询按日期口径返回
	for _, row := range []*statdata.RepoMetric{
		{Platform: `cnb`, Repo: `a/b`, Date: `2026-01-03`, Stars: 8, Forks: 3, Commits: 15, Updated: 300},
		{Platform: `cnb`, Repo: `a/b`, Date: `2026-01-05`, Stars: 9, Forks: 4, Commits: 18, Updated: 400},
	} {
		if err := repo.UpsertRepoMetric(row); err != nil {
			t.Fatalf("UpsertRepoMetric 追加失败: %v", err)
		}
	}
	latest, err = repo.LatestRepoMetric(`cnb`, `a/b`)
	if err != nil || latest == nil || strings.Compare(latest.Date, `2026-01-05`) != 0 || latest.Stars != 9 || latest.Commits != 18 {
		t.Fatalf("最新快照应为 2026-01-05: %+v %v", latest, err)
	}
	rows, err := repo.ListRepoMetrics(`cnb`, `a/b`, `2026-01-01`, `2026-01-03`)
	if err != nil || len(rows) != 2 || strings.Compare(rows[0].Date, `2026-01-01`) != 0 || strings.Compare(rows[1].Date, `2026-01-03`) != 0 {
		t.Fatalf("区间快照异常: %+v %v", rows, err)
	}
	before, err := repo.LatestRepoMetricBefore(`cnb`, `a/b`, `2026-01-04`)
	if err != nil || before == nil || strings.Compare(before.Date, `2026-01-03`) != 0 {
		t.Fatalf("基线快照应为 2026-01-03: %+v %v", before, err)
	}
	if none, err := repo.LatestRepoMetricBefore(`cnb`, `a/b`, `2026-01-01`); err != nil || none != nil {
		t.Fatalf("无更早快照应返回 (nil,nil): %v %+v", err, none)
	}
}
