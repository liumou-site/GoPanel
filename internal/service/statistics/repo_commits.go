// repo_commits.go 仓库默认分支提交次数的取数（CNB / GitHub）。
//
// CNB：提交列表接口单页上限 100 且无总数头，按页累计直到返回不足一页；
// GitHub：/commits?per_page=1 的 Link 头 rel="last" 即最后一页页码（= 提交总数）。
package statistics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"cnb.cool/cnb/sdk/go-cnb/cnb"
)

// CNB 提交列表分页常量
const (
	// cnbCommitPageSize CNB 提交列表单页条数（接口上限 100）
	cnbCommitPageSize = 100
	// cnbCommitMaxPages 提交数翻页上限（100 页 = 10000 条提交，防止异常仓库无限翻页）
	cnbCommitMaxPages = 100
)

// countCNBCommits 通过提交列表分页累计 CNB 仓库默认分支的提交总数。
func countCNBCommits(ctx context.Context, client *cnb.Client, slug string) (int, error) {
	total := 0
	for page := 1; page <= cnbCommitMaxPages; page++ {
		list, resp, err := client.Git.ListCommits(ctx, slug, &cnb.ListCommitsOptions{
			Page:     page,
			PageSize: cnbCommitPageSize,
		})
		if err != nil {
			if resp != nil && resp.Response != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			return 0, fmt.Errorf(`CNB 提交列表请求失败: %w`, err)
		}
		total += len(list)
		if len(list) < cnbCommitPageSize {
			return total, nil
		}
	}
	return 0, fmt.Errorf(`CNB 提交数超过翻页上限（%d 页）`, cnbCommitMaxPages)
}

// fetchGitHubCommitCount 取 GitHub 仓库默认分支的提交总数：
// /commits?per_page=1 的 Link 头 rel="last" 页码即总数；无下一页时以返回条数为准。
func fetchGitHubCommitCount(ctx context.Context, apiHost, slug, token string) (int, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(apiHost), `/`) + `/repos/` + slug + `/commits?per_page=1`
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, fmt.Errorf(`构造 GitHub 提交数请求失败: %w`, err)
	}
	req.Header.Set(`User-Agent`, `GoPanel-Statistics/1.0`)
	req.Header.Set(`Accept`, `application/vnd.github+json`)
	if strings.Compare(strings.TrimSpace(token), ``) != 0 {
		req.Header.Set(`Authorization`, `Bearer `+token)
	}
	resp, err := repoHTTPClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf(`GitHub 提交数请求失败: %w`, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusConflict {
		// 空仓库（没有任何提交）GitHub 返回 409
		return 0, nil
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf(`GitHub 提交数接口返回 HTTP %d`, resp.StatusCode)
	}
	if pages, ok := githubLastPage(resp.Header.Get(`Link`)); ok {
		return pages, nil
	}
	var items []json.RawMessage
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&items); err != nil {
		return 0, fmt.Errorf(`解析 GitHub 提交数响应失败: %w`, err)
	}
	return len(items), nil
}

// githubLastPage 解析 GitHub 分页 Link 头中的 rel="last" 页码。
func githubLastPage(linkHeader string) (int, bool) {
	for _, part := range strings.Split(linkHeader, `,`) {
		segs := strings.Split(part, `;`)
		if len(segs) < 2 {
			continue
		}
		hasLast := false
		for _, seg := range segs[1:] {
			if strings.Compare(strings.TrimSpace(seg), `rel="last"`) == 0 {
				hasLast = true
				break
			}
		}
		if !hasLast {
			continue
		}
		raw := strings.TrimSpace(segs[0])
		raw = strings.TrimPrefix(raw, `<`)
		raw = strings.TrimSuffix(raw, `>`)
		u, err := url.Parse(raw)
		if err != nil {
			return 0, false
		}
		pages, err := strconv.Atoi(u.Query().Get(`page`))
		if err != nil || pages < 0 {
			return 0, false
		}
		return pages, true
	}
	return 0, false
}
