// repo_query.go 仓库收藏 / Fork / 提交次数指标的只读查询与后台采集循环。
//
// 读接口只查本地快照表，不在页面请求路径上访问外部平台（避免限流与慢请求）；
// 后台采集循环首次启动立即抓一次，之后按固定间隔刷新当天快照。
package statistics

import (
	"context"
	"errors"
	"fmt"
	"time"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
	"cnb.cool/liumou178/GoPanel/internal/util"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// RepoCollectInterval 仓库指标后台采集间隔（每小时刷新一次当天快照）
const RepoCollectInterval = time.Hour

// repoStatsWindow 一次趋势查询的时间窗口（本地时区日期口径）。
type repoStatsWindow struct {
	start    time.Time // 窗口首日零点
	days     int       // 天数
	fromDate string    // 起始日期（YYYY-MM-DD）
	toDate   string    // 结束日期（YYYY-MM-DD，今天）
}

// newRepoStatsWindow 按请求天数构造时间窗口（天数兜底与上限复用 normalizeLimit）。
func newRepoStatsWindow(days int) repoStatsWindow {
	days = normalizeLimit(days, defaultTrendDays)
	loc := time.Now().Location()
	start := startOfDay(time.Now().In(loc).AddDate(0, 0, -(days - 1)))
	return repoStatsWindow{
		start:    start,
		days:     days,
		fromDate: start.Format(`2006-01-02`),
		toDate:   time.Now().In(loc).Format(`2006-01-02`),
	}
}

// RepoStats 返回全部平台仓库的当前收藏 / Fork / 提交次数与最近 days 天趋势。
func (s *Service) RepoStats(days int) ([]statdata.RepoStats, error) {
	window := newRepoStatsWindow(days)
	out := make([]statdata.RepoStats, 0, len(s.repos))
	for _, spec := range s.repos {
		item, err := s.repoStatsOf(spec, window)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// repoStatsOf 查询单个仓库的当前值与趋势并拼装响应。
func (s *Service) repoStatsOf(spec RepoSpec, window repoStatsWindow) (statdata.RepoStats, error) {
	latest, err := s.repo.LatestRepoMetric(spec.Platform, spec.Repo)
	if err != nil {
		return statdata.RepoStats{}, fmt.Errorf(`查询仓库最新指标失败: %w`, err)
	}
	rows, err := s.repo.ListRepoMetrics(spec.Platform, spec.Repo, window.fromDate, window.toDate)
	if err != nil {
		return statdata.RepoStats{}, fmt.Errorf(`查询仓库指标趋势失败: %w`, err)
	}
	prev, err := s.repo.LatestRepoMetricBefore(spec.Platform, spec.Repo, window.fromDate)
	if err != nil {
		return statdata.RepoStats{}, fmt.Errorf(`查询仓库指标基线失败: %w`, err)
	}
	return buildRepoStats(repoStatsData{spec: spec, latest: latest, prev: prev, rows: rows}, window), nil
}

// repoStatsData 拼装单个仓库响应用的查询结果集合。
type repoStatsData struct {
	spec   RepoSpec
	latest *statdata.RepoMetric
	prev   *statdata.RepoMetric
	rows   []*statdata.RepoMetric
}

// buildRepoStats 按日补全趋势（缺失日期沿用上一个已知快照）。
func buildRepoStats(data repoStatsData, window repoStatsWindow) statdata.RepoStats {
	out := statdata.RepoStats{
		Platform: data.spec.Platform,
		Repo:     data.spec.Repo,
		RepoURL:  data.spec.RepoURL,
		Trend:    make([]statdata.RepoMetricPoint, 0, window.days),
	}
	if data.latest != nil {
		out.Stars = data.latest.Stars
		out.Forks = data.latest.Forks
		out.Commits = data.latest.Commits
		out.UpdatedAt = util.ToInt64(data.latest.Updated)
	}
	byDate := make(map[string]*statdata.RepoMetric, len(data.rows))
	for _, row := range data.rows {
		byDate[row.Date] = row
	}
	stars, forks := 0, 0
	if data.prev != nil {
		stars, forks = data.prev.Stars, data.prev.Forks
	}
	for i := 0; i < window.days; i++ {
		date := window.start.AddDate(0, 0, i).Format(`2006-01-02`)
		if row := byDate[date]; row != nil {
			stars, forks = row.Stars, row.Forks
		}
		out.Trend = append(out.Trend, statdata.RepoMetricPoint{Date: date, Stars: stars, Forks: forks})
	}
	return out
}

// RepoCollector 仓库指标后台采集器。
type RepoCollector struct {
	interval time.Duration               // 采集间隔
	collect  func(context.Context) error // 单轮采集实现
}

// NewRepoCollector 创建后台采集器（首次立即采集，之后按间隔刷新）。
func NewRepoCollector(svc *Service) *RepoCollector {
	if svc == nil {
		svc = New()
	}
	return &RepoCollector{interval: RepoCollectInterval, collect: svc.CollectRepoMetrics}
}

// Start 启动后台采集，返回停止函数（取消并等待循环退出，避免 goroutine 泄漏）。
func (c *RepoCollector) Start() func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.run(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

// run 采集循环：启动先抓一次，随后每个间隔刷新。
func (c *RepoCollector) run(ctx context.Context) {
	c.collectOnce(ctx)
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.collectOnce(ctx)
		}
	}
}

// collectOnce 执行一轮采集并记录失败告警（取消导致的失败不告警）。
func (c *RepoCollector) collectOnce(ctx context.Context) {
	if err := c.collect(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Warn(`采集仓库指标失败`, zap.Error(err))
	}
}
