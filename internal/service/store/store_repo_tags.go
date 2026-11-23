// store_repo_tags.go 二进制应用的源码仓库 tag 拉取：GitHub / Gitee / CNB 三平台。
//
// 这条链路只服务二进制应用（storeAppVersionTags 的 binary 分支）；容器应用的
// 版本只取镜像仓库实际 tag（store_repo_tags_image.go），不读项目 Git tag。
// GitHub / Gitee 走公开 REST 接口，CNB 走官方 SDK（client.Git.ListTags，
// 见 store_repo_tags_cnb.go）。
//
// GitHub / Gitee 请求统一带 per_page 提升单页容量（storeTagFetchPageSize）；
// GitHub 匿名限流 60 次/小时，配置 GOPANEL_GITHUB_TOKEN 可提升额度。
//
// 触发条件只看「能否识别出项目地址」：应用声明了 repository 就按平台拉取，
// 未声明时用描述文件所在仓库主页兜底（自注册方式），**不再要求 open_source**——
// 否则平台上未声明开源的存量应用永远拿不到版本列表，只能安装注册版本。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// storeTagHTTPTimeout tag 拉取超时（与商店文件拉取对齐）
const storeTagHTTPTimeout = 20 * time.Second

// storeTagLimit 单次返回的版本数量上限（最新在前）
const storeTagLimit = 50

// storeTagFetchPageSize tags 接口单次请求的每页容量（GitHub / Gitee 均支持
// per_page 且上限 100，此前不带参数：GitHub 默认只返回 30 条）。本地排序 +
// 截断到 storeTagLimit，单页取数只对 tag 总数不超过页容量的仓库是完整的；
// 两平台排序相反 —— GitHub 最新在前（首页即最新 tag），Gitee 最旧在前
// （超出页容量会漏最新 tag，与此前不带参数时的默认行为一致）。
const storeTagFetchPageSize = 100

// 版本列表的取数来源（StoreRepoTagsResult.Source）
const (
	storeTagSourceGit      = `git`      // 二进制应用的项目源码仓库 Git tag
	storeTagSourceRegistry = `registry` // 容器应用的镜像仓库实际 tag（CNB 制品库 / Registry v2）
)

// StoreRepoTag 项目的一个版本 tag。
type StoreRepoTag struct {
	Name string `json:"name"` // tag 名（如 v1.2.3）
	SHA  string `json:"sha"`  // 指向的提交（平台未提供时为空）
	Date string `json:"date"` // 提交时间（RFC3339，平台未提供时为空）
}

// StoreRepoTagsResult 一个项目的 tag 版本列表（最新在前）。
type StoreRepoTagsResult struct {
	RepoURL  string         `json:"repo_url"`          // 项目地址（应用描述的 repository 或兜底换算的仓库主页）
	Platform string         `json:"platform"`          // 平台标识（github / gitee / cnb）
	Source   string         `json:"source"`            // 取数来源（git / registry）
	Tags     []StoreRepoTag `json:"tags"`              // tag 列表（最新在前；返回前端前按商店设置截断）
	Warning  string         `json:"warning,omitempty"` // 取数失败 / 快照过期的原因：列表为空但允许用户手填自定义 tag
	// UpdatedAt 该列表最后一次成功同步的时间（Unix 秒，0=本次实时取数或从未成功）：
	// 安装向导据此展示「最后更新」，用户能判断列表是不是旧的
	UpdatedAt int64 `json:"updated_at,omitempty"`
}

// storeGitHubTokenEnv GitHub 访问令牌环境变量：tags 接口匿名访问限流 60 次/小时，
// 商店同步会按应用逐个请求，配置令牌（classic / fine-grained PAT 均可）后
// 提升到 5000 次/小时
const storeGitHubTokenEnv = `GOPANEL_GITHUB_TOKEN` // #nosec G101 -- 常量是环境变量名而非令牌值，令牌由 os.Getenv 运行时读取

// storeGitHubToken 返回可用的 GitHub 访问令牌（未配置时为空串）
func storeGitHubToken() string {
	return strings.TrimSpace(os.Getenv(storeGitHubTokenEnv))
}

// storeRepoTarget 从项目地址解析出的平台与接口信息。
type storeRepoTarget struct {
	Platform string // github / gitee / cnb
	Slug     string // 仓库标识（owner/repo；CNB 允许多级 namespace）
	Host     string // 站点基址（CNB SDK 客户端的 BaseURL，如 https://cnb.cool）
	APIURL   string // tags 接口地址（GitHub / Gitee 的 HTTP 取数地址）
}

// storePlatformTagLabels 平台展示名（错误提示用）
var storePlatformTagLabels = map[string]string{
	`github`: `GitHub`,
	`gitee`:  `Gitee`,
	`cnb`:    `CNB`,
}

// parseStoreRepoTarget 解析项目地址为平台 tag 接口信息。
// 支持带/不带协议、带 .git 后缀、带尾斜杠；CNB 允许多级 namespace，
// 并兼容带 /-/tree/<分支>、/-/git/raw/<分支>/... 等平台路径后缀的地址。
func parseStoreRepoTarget(repoURL string) (*storeRepoTarget, error) {
	raw := strings.TrimSpace(repoURL)
	if raw == `` {
		return nil, fmt.Errorf(`项目地址为空`)
	}
	if !strings.Contains(raw, `://`) {
		raw = `https://` + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf(`项目地址无法解析: %w`, err)
	}
	host := strings.ToLower(parsed.Hostname())
	path := strings.Trim(parsed.Path, `/`)
	// 兼容 CNB 平台路径后缀（/-/tree/...、/-/git/raw/... 等）：只取 /-/ 之前部分
	if idx := strings.Index(path, `/-/`); idx >= 0 {
		path = path[:idx]
	}
	path = strings.TrimSuffix(path, `.git`)
	segments := strings.Split(path, `/`)
	owner, repo := ``, ``
	for _, seg := range segments {
		if seg == `` {
			continue
		}
		if owner == `` {
			owner = seg
		} else if repo == `` {
			repo = seg
			break // GitHub/Gitee 只取 owner/repo 两级
		}
	}
	switch host {
	case `github.com`:
		return storeRepoTargetOf(`github`, owner, repo,
			`https://api.github.com/repos/%s/%s/tags`)
	case `gitee.com`:
		return storeRepoTargetOf(`gitee`, owner, repo,
			`https://gitee.com/api/v5/repos/%s/%s/tags`)
	case `cnb.cool`:
		slug := strings.Join(nonEmptySegments(segments), `/`)
		if slug == `` {
			return nil, fmt.Errorf(`无法从项目地址识别 CNB 仓库（cnb.cool/<namespace>/<repo>）`)
		}
		return &storeRepoTarget{
			Platform: `cnb`,
			Slug:     slug,
			Host:     storeCNBWebHost,
			APIURL:   storeCNBWebHost + `/` + slug + `/-/git/tags`,
		}, nil
	default:
		return nil, fmt.Errorf(`暂不支持的平台（%s）：仅支持 GitHub（github.com）、Gitee（gitee.com）、CNB（cnb.cool）`, host)
	}
}

// storeRepoTargetOf 校验 owner/repo 并拼出 tags 接口地址（统一带 per_page，
// 见 storeTagFetchPageSize）
func storeRepoTargetOf(platform, owner, repo, apiPattern string) (*storeRepoTarget, error) {
	if owner == `` || repo == `` {
		return nil, fmt.Errorf(`无法从项目地址识别 %s 仓库（应为 %s.com/<owner>/<repo>）`,
			storePlatformTagLabels[platform], platform)
	}
	host := `https://` + platform + `.com`
	target := &storeRepoTarget{
		Platform: platform,
		Slug:     owner + `/` + repo,
		Host:     host,
		APIURL: fmt.Sprintf(apiPattern, owner, repo) +
			`?per_page=` + strconv.Itoa(storeTagFetchPageSize),
	}
	if platform == `gitee` {
		target.Host = `https://gitee.com`
	}
	return target, nil
}

// nonEmptySegments 过滤空路径段
func nonEmptySegments(segments []string) []string {
	out := make([]string, 0, len(segments))
	for _, seg := range segments {
		if seg != `` {
			out = append(out, seg)
		}
	}
	return out
}

// FetchStoreRepoTags 拉取项目 Git tag 版本列表（实时请求，最新在前）。
func FetchStoreRepoTags(repoURL string) (*StoreRepoTagsResult, error) {
	target, err := parseStoreRepoTarget(repoURL)
	if err != nil {
		return nil, err
	}
	tags, err := fetchStoreGitTags(target)
	if err != nil {
		return nil, fmt.Errorf(`拉取 %s 版本列表失败: %w`, storePlatformTagLabels[target.Platform], err)
	}
	return newStoreRepoTagsResult(repoURL, target.Platform, storeTagSourceGit, tags), nil
}

// newStoreRepoTagsResult 统一收口结果构造：排序 + 空列表归一。
// 这里**不截断**：每日同步落库要存全量 tag，管理员改展示数量后立即生效；
// 返回前端前由 limitStoreRepoTags 按商店设置收敛。
func newStoreRepoTagsResult(repoURL, platform, source string, tags []StoreRepoTag) *StoreRepoTagsResult {
	sortStoreTags(tags)
	if tags == nil {
		tags = []StoreRepoTag{}
	}
	return &StoreRepoTagsResult{
		RepoURL:  strings.TrimSpace(repoURL),
		Platform: platform,
		Source:   source,
		Tags:     tags,
	}
}

// limitStoreRepoTags 按商店设置收敛展示数量（只用于返回前端，不修改入参）。
// 商店设置非正数时回退上游拉取上限 storeTagLimit。
func limitStoreRepoTags(result *StoreRepoTagsResult) *StoreRepoTagsResult {
	if result == nil {
		return nil
	}
	limit := storeVersionTagLimit()
	if limit <= 0 {
		limit = storeTagLimit
	}
	view := *result
	if len(view.Tags) > limit {
		view.Tags = view.Tags[:limit]
	}
	if view.Tags == nil {
		view.Tags = []StoreRepoTag{}
	}
	return &view
}

// fetchStoreGitTags 按平台请求 Git tag 列表并统一为 StoreRepoTag。
func fetchStoreGitTags(target *storeRepoTarget) ([]StoreRepoTag, error) {
	if target.Platform == `cnb` {
		return fetchStoreCNBGitTags(target)
	}
	// GitHub 匿名访问限流 60 次/小时（商店同步按应用逐个请求，容易撞限），
	// 配置了令牌时带上；Gitee 暂无此压力，保持匿名
	token := ``
	if target.Platform == `github` {
		token = storeGitHubToken()
	}
	body, err := storeTagHTTPGet(target.APIURL, token)
	if err != nil {
		return nil, err
	}
	// GitHub / Gitee 两平台 tags 响应同构：[{name, commit:{sha}}]
	var rows []struct {
		Name   string `json:"name"`
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf(`解析 tags 响应失败: %w`, err)
	}
	tags := make([]StoreRepoTag, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, StoreRepoTag{Name: row.Name, SHA: row.Commit.SHA})
	}
	return tags, nil
}

// storeTagHTTPGet 请求 tags 接口（JSON 响应；与商店文件拉取同一套超时/UA/限流约定）。
// token 非空时携带 Bearer 鉴权头（GitHub 令牌提升限流额度，见 storeGitHubToken）。
func storeTagHTTPGet(target, token string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), storeTagHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(`User-Agent`, `GoPanel-Store/1.0`)
	req.Header.Set(`accept`, `application/json`)
	if token = strings.TrimSpace(token); token != `` {
		req.Header.Set(`Authorization`, `Bearer `+token)
	}
	resp, err := httpx.DefaultClient().Do(req)
	if err != nil || resp == nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(`接口返回 HTTP %d`, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return data, nil
}
