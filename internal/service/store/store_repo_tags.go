// store_repo_tags.go 开源应用的版本 tag 拉取：适配 GitHub / Gitee / CNB 三个平台。
//
// 应用描述声明 open_source = true 时必须附上 repository 项目地址；面板据此
// 实时拉取项目的 tag 列表作为「版本列表」（最新在前），无需在描述里手工维护。
// 各平台适配：
//   - GitHub：api.github.com/repos/<owner>/<repo>/tags（公开仓库匿名可读）
//   - Gitee ：gitee.com/api/v5/repos/<owner>/<repo>/tags（公开仓库匿名可读）
//   - CNB   ：cnb.cool/<slug>/-/git/tags（站点侧接口，公开仓库匿名可读，需
//     accept: application/json；OpenAPI api.cnb.cool 需要令牌，面板场景不适用）
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// storeTagHTTPTimeout tag 拉取超时（与商店文件拉取对齐）
const storeTagHTTPTimeout = 20 * time.Second

// storeTagLimit 单次返回的版本数量上限（最新在前）
const storeTagLimit = 50

// StoreRepoTag 开源仓库的一个版本 tag。
type StoreRepoTag struct {
	Name string `json:"name"` // tag 名（如 v1.2.3）
	SHA  string `json:"sha"`  // 指向的提交（平台未提供时为空）
	Date string `json:"date"` // 提交时间（RFC3339，平台未提供时为空）
}

// StoreRepoTagsResult 一个开源项目的 tag 版本列表（最新在前）。
type StoreRepoTagsResult struct {
	RepoURL  string         `json:"repo_url"` // 项目地址（应用描述的 repository）
	Platform string         `json:"platform"` // 平台标识（github / gitee / cnb）
	Tags     []StoreRepoTag `json:"tags"`     // tag 列表（最新在前，上限 storeTagLimit）
}

// storeRepoTarget 从项目地址解析出的平台与接口信息。
type storeRepoTarget struct {
	Platform string // github / gitee / cnb
	Slug     string // 仓库标识（owner/repo；CNB 允许多级 namespace）
	APIURL   string // tags 接口地址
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
			APIURL:   `https://cnb.cool/` + slug + `/-/git/tags`,
		}, nil
	default:
		return nil, fmt.Errorf(`暂不支持的平台（%s）：仅支持 GitHub（github.com）、Gitee（gitee.com）、CNB（cnb.cool）`, host)
	}
}

// storeRepoTargetOf 校验 owner/repo 并拼出 tags 接口地址
func storeRepoTargetOf(platform, owner, repo, apiPattern string) (*storeRepoTarget, error) {
	if owner == `` || repo == `` {
		return nil, fmt.Errorf(`无法从项目地址识别 %s 仓库（应为 %s.com/<owner>/<repo>）`,
			storePlatformTagLabels[platform], platform)
	}
	return &storeRepoTarget{
		Platform: platform,
		Slug:     owner + `/` + repo,
		APIURL:   fmt.Sprintf(apiPattern, owner, repo),
	}, nil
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

// FetchStoreRepoTags 拉取开源项目的 tag 版本列表（实时请求，最新在前）。
func FetchStoreRepoTags(repoURL string) (*StoreRepoTagsResult, error) {
	target, err := parseStoreRepoTarget(repoURL)
	if err != nil {
		return nil, err
	}
	names, err := fetchStoreTagsByPlatform(target)
	if err != nil {
		return nil, fmt.Errorf(`拉取 %s 版本列表失败: %w`, storePlatformTagLabels[target.Platform], err)
	}
	sortStoreTags(names)
	if len(names) > storeTagLimit {
		names = names[:storeTagLimit]
	}
	result := &StoreRepoTagsResult{
		RepoURL:  strings.TrimSpace(repoURL),
		Platform: target.Platform,
		Tags:     names,
	}
	if result.Tags == nil {
		result.Tags = []StoreRepoTag{}
	}
	return result, nil
}

// fetchStoreTagsByPlatform 按平台请求 tags 接口并统一为 StoreRepoTag。
func fetchStoreTagsByPlatform(target *storeRepoTarget) ([]StoreRepoTag, error) {
	body, err := storeTagHTTPGet(target.APIURL)
	if err != nil {
		return nil, err
	}
	switch target.Platform {
	case `github`, `gitee`:
		// 两平台 tags 响应同构：[{name, commit:{sha}}]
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
	default: // cnb：[{name, commit:{sha, commit:{author:{date}}}}]
		var rows []struct {
			Name   string `json:"name"`
			Commit struct {
				SHA    string `json:"sha"`
				Commit struct {
					Author struct {
						Date string `json:"date"`
					} `json:"author"`
				} `json:"commit"`
			} `json:"commit"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf(`解析 tags 响应失败: %w`, err)
		}
		tags := make([]StoreRepoTag, 0, len(rows))
		for _, row := range rows {
			tags = append(tags, StoreRepoTag{Name: row.Name, SHA: row.Commit.SHA, Date: row.Commit.Commit.Author.Date})
		}
		return tags, nil
	}
}

// storeTagHTTPGet 请求 tags 接口（JSON 响应；与商店文件拉取同一套超时/UA/限流约定）
func storeTagHTTPGet(target string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), storeTagHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(`User-Agent`, `GoPanel-Store/1.0`)
	req.Header.Set(`accept`, `application/json`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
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

// sortStoreTags 版本形 tag（v 前缀 + 数字开头）按版本从新到旧排序，
// 其余 tag（dev / latest 等流动标签）保持平台返回顺序排在后面。
func sortStoreTags(tags []StoreRepoTag) {
	sort.SliceStable(tags, func(i, j int) bool {
		return storeTagNewer(tags[i], tags[j])
	})
}

// storeTagNewer 判断 a 是否应排在 b 前面（版本形 tag 用 StoreVersionNewer 比较）。
func storeTagNewer(a, b StoreRepoTag) bool {
	aVersion, bVersion := isStoreVersionTag(a.Name), isStoreVersionTag(b.Name)
	switch {
	case aVersion && !bVersion:
		return true
	case !aVersion:
		return false
	case !bVersion:
		return false
	}
	return StoreVersionNewer(a.Name, b.Name)
}

// isStoreVersionTag 是否为版本形 tag：剥离 v/V 前缀后以数字开头（如 v1.2.3、2024.01）。
func isStoreVersionTag(name string) bool {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(strings.TrimPrefix(name, `v`), `V`)
	if name == `` {
		return false
	}
	return name[0] >= '0' && name[0] <= '9'
}
