// repo_fetch.go 代码托管平台仓库指标的实时取数（CNB / GitHub）。
//
// 取三个公开数字：收藏（Star）数、Fork 数与默认分支提交次数。CNB 走官方 SDK 的
// 仓库详情接口（站点侧公开仓库匿名可读，失败且配置了令牌时回退 OpenAPI）；GitHub 走公开
// REST 接口（匿名限流 60 次/小时，配置 GOPANEL_GITHUB_TOKEN 可提升到 5000 次/小时）。
package statistics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"cnb.cool/cnb/sdk/go-cnb/cnb"
)

// 仓库指标取数常量
const (
	// repoCNBWebHost CNB 站点侧基址（公开仓库匿名可读）
	repoCNBWebHost = `https://cnb.cool`
	// repoCNBAPIHost CNB OpenAPI 基址（私有仓库 / 回退路径需要令牌）
	repoCNBAPIHost = `https://api.cnb.cool`
	// repoGitHubAPIHost GitHub REST API 基址
	repoGitHubAPIHost = `https://api.github.com`
	// repoHTTPTimeout 单次指标请求超时
	repoHTTPTimeout = 20 * time.Second
	// repoGitHubTokenEnv GitHub 访问令牌环境变量（与商店同步共用）
	repoGitHubTokenEnv = `GOPANEL_GITHUB_TOKEN` // #nosec G101 -- 常量是环境变量名而非令牌值，令牌由 os.Getenv 运行时读取
	// repoCNBTokenEnv CNB 访问令牌环境变量（与商店 / 升级检测共用）
	repoCNBTokenEnv = `GOPANEL_CNB_TOKEN` // #nosec G101 -- 常量是环境变量名而非令牌值，令牌由 os.Getenv 运行时读取
	// repoCNBTokenFallbackEnv CNB 访问令牌兜底环境变量（升级检测使用）
	repoCNBTokenFallbackEnv = `GOPANEL_UPGRADE_TOKEN` // #nosec G101 -- 常量是环境变量名而非令牌值，令牌由 os.Getenv 运行时读取
	// repoSDKAccept go-cnb SDK 写死的媒体类型（站点侧匿名只认 application/json）
	repoSDKAccept = `application/vnd.cnb.api+json`
)

// RepoMetricValues 一次取数的结果（当前收藏 / Fork / 提交次数累计数）。
type RepoMetricValues struct {
	Stars   int // 收藏（Star）数
	Forks   int // Fork 数
	Commits int // 默认分支提交总数
}

// repoHTTPClient 仓库指标取数客户端（默认 Transport 遵循 HTTP_PROXY 环境变量）。
var repoHTTPClient = &http.Client{Timeout: repoHTTPTimeout}

// repoGitHubToken 返回可用的 GitHub 访问令牌（未配置时为空串）。
func repoGitHubToken() string {
	return strings.TrimSpace(os.Getenv(repoGitHubTokenEnv))
}

// repoCNBToken 返回可用的 CNB 访问令牌（未配置时为空串）。
func repoCNBToken() string {
	if token := strings.TrimSpace(os.Getenv(repoCNBTokenEnv)); strings.Compare(token, ``) != 0 {
		return token
	}
	return strings.TrimSpace(os.Getenv(repoCNBTokenFallbackEnv))
}

// repoAcceptJSON 把 SDK 写死的 Accept 改写为 application/json（站点侧匿名只认它）。
type repoAcceptJSON struct{}

// RoundTrip 实现 http.RoundTripper：仅改写 Accept 头，其余原样透传。
func (repoAcceptJSON) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.Compare(req.Header.Get(`Accept`), repoSDKAccept) == 0 {
		req.Header.Set(`Accept`, `application/json`)
	}
	return http.DefaultTransport.RoundTrip(req)
}

// cnbRepoFetchTarget CNB 取数的目标描述（基址 / 仓库 / 令牌）。
type cnbRepoFetchTarget struct {
	WebHost string // 站点侧基址
	APIHost string // OpenAPI 基址
	Repo    string // 仓库标识（owner/repo）
	Token   string // 访问令牌（可为空）
}

// fetchCNBRepoStats 拉取 CNB 仓库当前收藏 / Fork 数：
// 先匿名走站点侧（公开仓库常态），失败且配置了令牌时再走 OpenAPI。
func fetchCNBRepoStats(ctx context.Context, target cnbRepoFetchTarget) (RepoMetricValues, error) {
	values, err := fetchCNBRepoStatsVia(ctx, target.WebHost, target.Repo, ``)
	if err == nil {
		return values, nil
	}
	if strings.Compare(target.Token, ``) != 0 {
		if authed, authedErr := fetchCNBRepoStatsVia(ctx, target.APIHost, target.Repo, target.Token); authedErr == nil {
			return authed, nil
		}
	}
	return RepoMetricValues{}, err
}

// fetchCNBRepoStatsVia 用指定基址与令牌请求一次 CNB 仓库详情。
func fetchCNBRepoStatsVia(ctx context.Context, base, slug, token string) (RepoMetricValues, error) {
	client, err := newCNBRepoClient(base, token)
	if err != nil {
		return RepoMetricValues{}, err
	}
	detail, resp, err := client.Repositories.GetByID(ctx, slug)
	if err != nil {
		// SDK 在非 2xx 时提前返回错误、不会关闭响应体：这里补关，避免连接与取消协程泄漏
		if resp != nil && resp.Response != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return RepoMetricValues{}, fmt.Errorf(`CNB 接口请求失败: %w`, err)
	}
	if detail == nil {
		return RepoMetricValues{}, fmt.Errorf(`CNB 接口返回空仓库信息`)
	}
	commits, err := countCNBCommits(ctx, client, slug)
	if err != nil {
		return RepoMetricValues{}, err
	}
	return RepoMetricValues{Stars: detail.StarCount, Forks: detail.ForkCount, Commits: commits}, nil
}

// newCNBRepoClient 构造 CNB SDK 客户端（基址补尾斜杠；令牌非空时携带鉴权头）。
func newCNBRepoClient(base, token string) (*cnb.Client, error) {
	client := cnb.NewClient(&http.Client{Timeout: repoHTTPTimeout, Transport: repoAcceptJSON{}})
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(base), `/`) + `/`)
	if err != nil {
		return nil, fmt.Errorf(`CNB 基址无效 %q: %w`, base, err)
	}
	client.BaseURL = u
	if strings.Compare(strings.TrimSpace(token), ``) != 0 {
		client = client.WithAuthToken(token)
	}
	return client, nil
}

// fetchGitHubRepoStats 拉取 GitHub 仓库当前收藏 / Fork 数。
func fetchGitHubRepoStats(ctx context.Context, apiHost, slug, token string) (RepoMetricValues, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(apiHost), `/`) + `/repos/` + slug
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return RepoMetricValues{}, fmt.Errorf(`构造 GitHub 请求失败: %w`, err)
	}
	req.Header.Set(`User-Agent`, `GoPanel-Statistics/1.0`)
	req.Header.Set(`Accept`, `application/vnd.github+json`)
	if strings.Compare(strings.TrimSpace(token), ``) != 0 {
		req.Header.Set(`Authorization`, `Bearer `+token)
	}
	resp, err := repoHTTPClient.Do(req)
	if err != nil {
		return RepoMetricValues{}, fmt.Errorf(`GitHub 接口请求失败: %w`, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return RepoMetricValues{}, fmt.Errorf(`GitHub 接口返回 HTTP %d`, resp.StatusCode)
	}
	payload := struct {
		StargazersCount int `json:"stargazers_count"` // 收藏数
		ForksCount      int `json:"forks_count"`      // Fork 数
	}{}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return RepoMetricValues{}, fmt.Errorf(`解析 GitHub 响应失败: %w`, err)
	}
	commits, err := fetchGitHubCommitCount(ctx, apiHost, slug, token)
	if err != nil {
		return RepoMetricValues{}, err
	}
	return RepoMetricValues{Stars: payload.StargazersCount, Forks: payload.ForksCount, Commits: commits}, nil
}
