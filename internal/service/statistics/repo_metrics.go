// repo_metrics.go 仓库收藏 / Fork / 提交次数指标的平台定义与采集落库。
//
// 采集口径：每个平台每次只抓「当前累计值」，按天 upsert 一条快照
// （stat_repo_metric）。趋势 = 每日快照序列，缺失日期沿用上一个已知值；
// 因此历史长度随统计端运行时间自然累积，不依赖各平台的历史接口。
package statistics

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
	statrepo "cnb.cool/liumou178/GoPanel/internal/repository/statistics"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// 平台标识与默认仓库
const (
	// PlatformCNB CNB 平台标识
	PlatformCNB = `cnb`
	// PlatformGitHub GitHub 平台标识
	PlatformGitHub = `github`
	// defaultCNBRepo 默认展示的 CNB 仓库（owner/repo）
	defaultCNBRepo = `liumou178/GoPanel`
	// defaultGitHubRepo 默认展示的 GitHub 仓库（owner/repo）
	defaultGitHubRepo = `liumou-site/GoPanel`
)

// RepoSpec 需要采集收藏 / Fork 指标的一个仓库。
type RepoSpec struct {
	Platform string // 平台标识（cnb / github）
	Repo     string // 仓库标识（owner/repo）
	RepoURL  string // 仓库主页地址
}

// NewWithRepos 创建统计服务并指定要采集的 CNB / GitHub 仓库（空值回落默认仓库）。
func NewWithRepos(cnbRepo, githubRepo string) *Service {
	return &Service{
		repo: statrepo.New(),
		repos: []RepoSpec{
			NewRepoSpec(PlatformCNB, cnbRepo),
			NewRepoSpec(PlatformGitHub, githubRepo),
		},
	}
}

// NewRepoSpec 按平台构造仓库描述（空仓库回落默认值，并补全仓库主页地址）。
func NewRepoSpec(platform, repo string) RepoSpec {
	slug := strings.TrimSpace(repo)
	switch platform {
	case PlatformCNB:
		if strings.Compare(slug, ``) == 0 {
			slug = defaultCNBRepo
		}
		return RepoSpec{Platform: PlatformCNB, Repo: slug, RepoURL: repoCNBWebHost + `/` + slug}
	case PlatformGitHub:
		if strings.Compare(slug, ``) == 0 {
			slug = defaultGitHubRepo
		}
		return RepoSpec{Platform: PlatformGitHub, Repo: slug, RepoURL: `https://github.com/` + slug}
	default:
		return RepoSpec{Platform: platform, Repo: slug}
	}
}

// repoMetricFetcher 单平台取数函数（便于单测注入假实现）。
type repoMetricFetcher func(ctx context.Context, spec RepoSpec) (RepoMetricValues, error)

// CollectRepoMetrics 采集全部平台仓库的当前收藏 / Fork / 提交次数并写入当天快照。
// 单个平台失败不影响其它平台；错误合并返回（采集循环只记告警，不中断服务）。
func (s *Service) CollectRepoMetrics(ctx context.Context) error {
	return s.collectRepoMetrics(ctx, s.repos, s.fetchRepoMetric)
}

// collectRepoMetrics 按给定仓库清单与取数函数采集并落库。
func (s *Service) collectRepoMetrics(ctx context.Context, specs []RepoSpec, fetch repoMetricFetcher) error {
	errs := make([]error, 0, len(specs))
	for _, spec := range specs {
		values, err := fetch(ctx, spec)
		if err != nil {
			errs = append(errs, fmt.Errorf(`采集 %s 仓库指标失败: %w`, spec.Platform, err))
			continue
		}
		now := time.Now()
		row := &statdata.RepoMetric{
			Platform: spec.Platform,
			Repo:     spec.Repo,
			Date:     now.Format(`2006-01-02`),
			Stars:    values.Stars,
			Forks:    values.Forks,
			Commits:  values.Commits,
			Updated:  util.ToUint(now.Unix()),
		}
		if err := s.repo.UpsertRepoMetric(row); err != nil {
			errs = append(errs, fmt.Errorf(`保存 %s 仓库指标失败: %w`, spec.Platform, err))
		}
	}
	return errors.Join(errs...)
}

// fetchRepoMetric 按平台分派到对应平台的取数实现。
func (s *Service) fetchRepoMetric(ctx context.Context, spec RepoSpec) (RepoMetricValues, error) {
	switch spec.Platform {
	case PlatformCNB:
		return fetchCNBRepoStats(ctx, cnbRepoFetchTarget{
			WebHost: repoCNBWebHost,
			APIHost: repoCNBAPIHost,
			Repo:    spec.Repo,
			Token:   repoCNBToken(),
		})
	case PlatformGitHub:
		return fetchGitHubRepoStats(ctx, repoGitHubAPIHost, spec.Repo, repoGitHubToken())
	default:
		return RepoMetricValues{}, fmt.Errorf(`不支持的平台 %q`, spec.Platform)
	}
}
