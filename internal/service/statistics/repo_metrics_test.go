package statistics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
)

// TestNewRepoSpec 平台仓库描述：空仓库回落默认值，主页地址随平台拼接。
func TestNewRepoSpec(t *testing.T) {
	cnb := NewRepoSpec(PlatformCNB, ``)
	if strings.Compare(cnb.Repo, defaultCNBRepo) != 0 || strings.Compare(cnb.RepoURL, `https://cnb.cool/`+defaultCNBRepo) != 0 {
		t.Fatalf("CNB 默认仓库描述异常: %+v", cnb)
	}
	gh := NewRepoSpec(PlatformGitHub, `  owner/repo  `)
	if strings.Compare(gh.Repo, `owner/repo`) != 0 || strings.Compare(gh.RepoURL, `https://github.com/owner/repo`) != 0 {
		t.Fatalf("GitHub 仓库描述异常: %+v", gh)
	}
	ghDefault := NewRepoSpec(PlatformGitHub, ``)
	if strings.Compare(ghDefault.Repo, defaultGitHubRepo) != 0 {
		t.Fatalf("GitHub 默认仓库异常: %+v", ghDefault)
	}
	other := NewRepoSpec(`gitee`, `a/b`)
	if strings.Compare(other.Platform, `gitee`) != 0 || strings.Compare(other.RepoURL, ``) != 0 {
		t.Fatalf("未知平台不应拼主页地址: %+v", other)
	}
}

// TestFetchGitHubRepoStats GitHub REST 取数：路径 / 鉴权头 / 数值解析与失败分支。
func TestFetchGitHubRepoStats(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get(`Authorization`)
		_ = json.NewEncoder(w).Encode(map[string]int{`stargazers_count`: 42, `forks_count`: 7})
	}))
	defer srv.Close()
	values, err := fetchGitHubRepoStats(context.Background(), srv.URL, `owner/repo`, `tok`)
	if err != nil || values.Stars != 42 || values.Forks != 7 {
		t.Fatalf("GitHub 取数异常: %+v %v", values, err)
	}
	if strings.Compare(gotPath, `/repos/owner/repo`) != 0 || strings.Compare(gotAuth, `Bearer tok`) != 0 {
		t.Fatalf("请求路径/鉴权头异常: path=%q auth=%q", gotPath, gotAuth)
	}

	badStatus := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer badStatus.Close()
	if _, err := fetchGitHubRepoStats(context.Background(), badStatus.URL, `owner/repo`, ``); err == nil || !strings.Contains(err.Error(), `HTTP 403`) {
		t.Fatalf("非 200 应报错并带状态码，实际 %v", err)
	}

	badJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer badJSON.Close()
	if _, err := fetchGitHubRepoStats(context.Background(), badJSON.URL, `owner/repo`, ``); err == nil || !strings.Contains(err.Error(), `解析 GitHub 响应失败`) {
		t.Fatalf("非法 JSON 应报解析错误，实际 %v", err)
	}
}

// TestFetchCNBRepoStats CNB 取数：站点侧匿名可读、Accept 改写、失败回退 OpenAPI。
func TestFetchCNBRepoStats(t *testing.T) {
	var gotPath, gotAccept string
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAccept = r.URL.Path, r.Header.Get(`Accept`)
		_ = json.NewEncoder(w).Encode(map[string]int{`star_count`: 12, `fork_count`: 4})
	}))
	defer web.Close()
	values, err := fetchCNBRepoStats(context.Background(), cnbRepoFetchTarget{
		WebHost: web.URL, APIHost: `https://unused.invalid`, Repo: `owner/repo`,
	})
	if err != nil || values.Stars != 12 || values.Forks != 4 {
		t.Fatalf("CNB 取数异常: %+v %v", values, err)
	}
	if strings.Compare(gotPath, `/owner/repo`) != 0 || strings.Compare(gotAccept, `application/json`) != 0 {
		t.Fatalf("CNB 请求路径/Accept 异常: path=%q accept=%q", gotPath, gotAccept)
	}

	// 站点侧失败且配置了令牌 → 回退 OpenAPI（携带 token 鉴权头）
	webFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer webFail.Close()
	var gotAuth string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get(`Authorization`)
		_ = json.NewEncoder(w).Encode(map[string]int{`star_count`: 20, `fork_count`: 6})
	}))
	defer api.Close()
	values, err = fetchCNBRepoStats(context.Background(), cnbRepoFetchTarget{
		WebHost: webFail.URL, APIHost: api.URL, Repo: `owner/repo`, Token: `secret-token`,
	})
	if err != nil || values.Stars != 20 || values.Forks != 6 {
		t.Fatalf("CNB 回退 OpenAPI 异常: %+v %v", values, err)
	}
	if !strings.Contains(gotAuth, `secret-token`) {
		t.Fatalf("OpenAPI 回退应携带令牌，实际 Authorization=%q", gotAuth)
	}

	// 站点侧失败且无令牌 → 直接返回站点侧错误
	if _, err := fetchCNBRepoStats(context.Background(), cnbRepoFetchTarget{
		WebHost: webFail.URL, APIHost: api.URL, Repo: `owner/repo`,
	}); err == nil {
		t.Fatal("无令牌时站点侧失败应返回错误")
	}
}

// TestCollectRepoMetrics 采集落库：成功平台写入当天快照、失败平台不阻断、同日幂等。
func TestCollectRepoMetrics(t *testing.T) {
	svc := newTestService(t)
	specs := []RepoSpec{
		NewRepoSpec(PlatformCNB, `owner/cnb`),
		NewRepoSpec(PlatformGitHub, `owner/gh`),
	}
	fetch := func(_ context.Context, spec RepoSpec) (RepoMetricValues, error) {
		if strings.Compare(spec.Platform, PlatformGitHub) == 0 {
			return RepoMetricValues{}, errTestFetch
		}
		return RepoMetricValues{Stars: 11, Forks: 3}, nil
	}
	err := svc.collectRepoMetrics(context.Background(), specs, fetch)
	if err == nil || !strings.Contains(err.Error(), `github`) {
		t.Fatalf("应合并返回 GitHub 采集失败错误，实际 %v", err)
	}
	today := time.Now().Format(`2006-01-02`)
	row, gerr := svc.repo.LatestRepoMetric(PlatformCNB, `owner/cnb`)
	if gerr != nil || row == nil || row.Stars != 11 || row.Forks != 3 || strings.Compare(row.Date, today) != 0 {
		t.Fatalf("CNB 当天快照异常: %+v %v", row, gerr)
	}
	if row, _ := svc.repo.LatestRepoMetric(PlatformGitHub, `owner/gh`); row != nil {
		t.Fatalf("采集失败不应写入快照: %+v", row)
	}

	// 同日再次采集：更新同一行而不是新增
	fetch = func(context.Context, RepoSpec) (RepoMetricValues, error) {
		return RepoMetricValues{Stars: 15, Forks: 5}, nil
	}
	if err := svc.collectRepoMetrics(context.Background(), specs, fetch); err != nil {
		t.Fatalf("第二次采集失败: %v", err)
	}
	rows, lerr := svc.repo.ListRepoMetrics(PlatformCNB, `owner/cnb`, today, today)
	if lerr != nil || len(rows) != 1 || rows[0].Stars != 15 || rows[0].Forks != 5 {
		t.Fatalf("同日快照应幂等更新: %+v %v", rows, lerr)
	}
}

// errTestFetch 采集单测的固定失败错误。
var errTestFetch = &testFetchError{}

type testFetchError struct{}

func (*testFetchError) Error() string { return `模拟取数失败` }

// TestRepoStatsTrend 趋势查询：区间快照 + 基线沿用 + 缺失日期补齐 + 无数据回落 0。
func TestRepoStatsTrend(t *testing.T) {
	svc := newTestService(t)
	now := time.Now()
	start := startOfDay(now).AddDate(0, 0, -2)
	day := func(offset int) string { return start.AddDate(0, 0, offset).Format(`2006-01-02`) }
	seed := []*statdata.RepoMetric{
		{Platform: PlatformCNB, Repo: defaultCNBRepo, Date: start.AddDate(0, 0, -3).Format(`2006-01-02`), Stars: 1, Forks: 1, Updated: 10},
		{Platform: PlatformCNB, Repo: defaultCNBRepo, Date: day(0), Stars: 3, Forks: 1, Updated: 20},
		{Platform: PlatformCNB, Repo: defaultCNBRepo, Date: day(2), Stars: 5, Forks: 2, Updated: 30},
	}
	for _, row := range seed {
		if err := svc.repo.UpsertRepoMetric(row); err != nil {
			t.Fatalf("准备快照失败: %v", err)
		}
	}
	stats, err := svc.RepoStats(3)
	if err != nil || len(stats) != 2 {
		t.Fatalf("RepoStats 应返回两个平台: %d %v", len(stats), err)
	}
	cnb := stats[0]
	if strings.Compare(cnb.Platform, PlatformCNB) != 0 || cnb.Stars != 5 || cnb.Forks != 2 || cnb.UpdatedAt != 30 {
		t.Fatalf("CNB 当前值异常: %+v", cnb)
	}
	if len(cnb.Trend) != 3 {
		t.Fatalf("趋势应为 3 个点，实际 %d", len(cnb.Trend))
	}
	// day0 3/1、day1 无快照沿用 3/1、day2 5/2
	want := []statdata.RepoMetricPoint{
		{Date: day(0), Stars: 3, Forks: 1},
		{Date: day(1), Stars: 3, Forks: 1},
		{Date: day(2), Stars: 5, Forks: 2},
	}
	for i, point := range cnb.Trend {
		if point != want[i] {
			t.Fatalf("趋势第 %d 点应为 %+v，实际 %+v", i, want[i], point)
		}
	}
	gh := stats[1]
	if strings.Compare(gh.Platform, PlatformGitHub) != 0 || gh.Stars != 0 || gh.Forks != 0 || gh.UpdatedAt != 0 || len(gh.Trend) != 3 {
		t.Fatalf("GitHub 无数据应回落 0: %+v", gh)
	}
	// 天数兜底：0 → 30，超上限 → 100
	if many, err := svc.RepoStats(0); err != nil || len(many[0].Trend) != 30 {
		t.Fatalf("days=0 应返回 30 个点: %v", err)
	}
	if capped, err := svc.RepoStats(500); err != nil || len(capped[0].Trend) != 100 {
		t.Fatalf("days 超上限应截到 100: %v", err)
	}
}

// TestRepoCollectorLifecycle 采集器启动先抓一次、按间隔刷新，停止后 goroutine 退出。
func TestRepoCollectorLifecycle(t *testing.T) {
	var calls int32
	done := make(chan struct{}, 8)
	collector := &RepoCollector{
		interval: 5 * time.Millisecond,
		collect: func(context.Context) error {
			if atomic.AddInt32(&calls, 1) >= 2 {
				select {
				case done <- struct{}{}:
				default:
				}
			}
			return nil
		},
	}
	stop := collector.Start()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("采集器未在预期时间内完成至少两轮采集")
	}
	stop()
	after := atomic.LoadInt32(&calls)
	time.Sleep(20 * time.Millisecond)
	if atomic.LoadInt32(&calls) != after {
		t.Fatal("停止后不应继续采集")
	}
}
