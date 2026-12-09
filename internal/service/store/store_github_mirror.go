// store_github_mirror.go GitHub 加速节点发现、校验与测速缓存。
//
// 候选来自系统设置的内置镜像与公开节点 API；只接受 https 且无凭据的站点根路径。
// 探测只在安装/升级任务或用户主动测速时执行，结果按 TTL 缓存，不进入列表热路径。
package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

const (
	githubMirrorProbeTimeout  = 6 * time.Second
	githubMirrorProbeTotal    = 8 * time.Second
	githubMirrorAPIReadLimit  = 64 << 10
	githubMirrorMaxCandidates = 6
	githubMirrorConcurrency   = 4
)

// githubMirrorCacheEntry 保存一次探测结果与其时间，按 TTL 复用。
type githubMirrorCacheEntry struct {
	Results  []settingsstore.MirrorProbeResult
	ProbedAt time.Time
	TTL      time.Duration
}

var (
	githubMirrorCacheMu sync.Mutex
	githubMirrorCache   = map[string]githubMirrorCacheEntry{}
)

// rankedGithubMirrors 返回按延迟排序的镜像探测结果；缓存命中时直接返回副本。
func rankedGithubMirrors(ctx context.Context, target string, cfg settingsstore.GithubAccelSettings) []settingsstore.MirrorProbeResult {
	key := target + `|` + strings.Join(cfg.Mirrors, `,`) + `|` + cfg.MirrorAPIURL
	ttl := time.Duration(cfg.ProbeIntervalMinutes) * time.Minute
	if cached := cachedGithubMirrors(key, ttl); cached != nil {
		return cached
	}
	candidates := githubMirrorCandidates(ctx, cfg)
	probeCtx := ctx
	if probeCtx == nil {
		probeCtx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(probeCtx, githubMirrorProbeTotal)
	defer cancel()
	results := probeGithubMirrors(probeCtx, candidates, target)
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Reachable != results[j].Reachable {
			return results[i].Reachable
		}
		if !results[i].Reachable {
			return results[i].Prefix < results[j].Prefix
		}
		return results[i].LatencyMS < results[j].LatencyMS
	})
	githubMirrorCacheMu.Lock()
	githubMirrorCache[key] = githubMirrorCacheEntry{Results: results, ProbedAt: time.Now(), TTL: ttl}
	githubMirrorCacheMu.Unlock()
	return append([]settingsstore.MirrorProbeResult(nil), results...)
}

// cachedGithubMirrors 读取未过期缓存（深拷贝，避免调用方改动缓存内容）。
func cachedGithubMirrors(key string, ttl time.Duration) []settingsstore.MirrorProbeResult {
	githubMirrorCacheMu.Lock()
	defer githubMirrorCacheMu.Unlock()
	entry, ok := githubMirrorCache[key]
	if !ok || ttl <= 0 || time.Since(entry.ProbedAt) > ttl {
		return nil
	}
	return append([]settingsstore.MirrorProbeResult(nil), entry.Results...)
}

// githubMirrorCandidates 合并内置与动态节点，去重并限制数量。
func githubMirrorCandidates(ctx context.Context, cfg settingsstore.GithubAccelSettings) []string {
	prefixes := append([]string(nil), cfg.Mirrors...)
	if strings.Compare(strings.TrimSpace(cfg.MirrorAPIURL), ``) != 0 {
		dynamic, err := fetchGithubMirrorAPI(ctx, cfg.MirrorAPIURL)
		if err != nil {
			logger.Warn(`获取 GitHub 动态加速节点失败，回退内置清单`,
				zap.String(`api`, strings.TrimSpace(cfg.MirrorAPIURL)), zap.Error(err))
		} else {
			prefixes = append(prefixes, dynamic...)
		}
	}
	out := make([]string, 0, githubMirrorMaxCandidates)
	seen := map[string]bool{}
	for _, raw := range prefixes {
		prefix, ok := settingsstore.NormalizeMirrorPrefix(raw)
		if !ok || seen[prefix] {
			continue
		}
		seen[prefix] = true
		out = append(out, prefix)
		if len(out) >= githubMirrorMaxCandidates {
			break
		}
	}
	return out
}

// fetchGithubMirrorAPI 读取公开节点列表：支持纯文本逐行 URL 与 JSON 字符串数组。
func fetchGithubMirrorAPI(ctx context.Context, apiURL string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(`User-Agent`, `GoPanel-Store/1.0`)
	resp, err := httpx.DefaultClient().Do(req)
	if err != nil || resp == nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, &githubMirrorAPIError{status: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, githubMirrorAPIReadLimit))
	if err != nil {
		return nil, err
	}
	return parseGithubMirrorList(string(data)), nil
}

// githubMirrorAPIError 携带非 200 状态码，便于日志区分来源故障。
type githubMirrorAPIError struct {
	status int
}

func (e *githubMirrorAPIError) Error() string {
	return `节点列表接口返回 HTTP ` + strconv.Itoa(e.status)
}

// parseGithubMirrorList 解析纯文本行或 JSON 数组，调用方再做 https 校验与去重。
func parseGithubMirrorList(body string) []string {
	text := strings.TrimSpace(body)
	if strings.HasPrefix(text, `[`) {
		var items []string
		if err := json.Unmarshal([]byte(text), &items); err == nil {
			return items
		}
		var objects []map[string]interface{}
		if err := json.Unmarshal([]byte(text), &objects); err == nil {
			out := make([]string, 0, len(objects))
			for _, item := range objects {
				for _, key := range []string{`url`, `prefix`, `endpoint`} {
					if value, ok := item[key].(string); ok {
						out = append(out, value)
						break
					}
				}
			}
			return out
		}
	}
	out := make([]string, 0, 8)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) || strings.HasPrefix(line, `[`) {
			continue
		}
		out = append(out, line)
	}
	return out
}

// probeGithubMirrors 并发探测候选；并发上限固定，整体超时由传入 ctx 控制。
func probeGithubMirrors(ctx context.Context, candidates []string, target string) []settingsstore.MirrorProbeResult {
	results := make([]settingsstore.MirrorProbeResult, len(candidates))
	sem := make(chan struct{}, githubMirrorConcurrency)
	var wg sync.WaitGroup
	for i, prefix := range candidates {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, item string) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = probeGithubMirror(ctx, item, target)
		}(i, prefix)
	}
	wg.Wait()
	return results
}

// probeGithubMirror 对单个节点发 HEAD 请求；405 视为可达（节点可能只禁 HEAD）。
func probeGithubMirror(ctx context.Context, prefix, target string) settingsstore.MirrorProbeResult {
	result := settingsstore.MirrorProbeResult{Name: githubMirrorName(prefix), Prefix: prefix}
	probeURL := strings.TrimRight(prefix, `/`) + `/` + strings.TrimLeft(target, `/`)
	parsed, err := url.Parse(probeURL)
	if err != nil || strings.Compare(parsed.Scheme, `https`) != 0 || parsed.User != nil {
		result.Error = `镜像地址不合法`
		return result
	}
	reqCtx, cancel := context.WithTimeout(ctx, githubMirrorProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, probeURL, nil)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	req.Header.Set(`User-Agent`, `GoPanel-Store/1.0`)
	start := time.Now()
	resp, err := httpx.DefaultClient().Do(req)
	result.LatencyMS = time.Since(start).Milliseconds()
	if err != nil || resp == nil {
		if err != nil {
			result.Error = err.Error()
		}
		return result
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || (resp.StatusCode >= 400 && resp.StatusCode != http.StatusMethodNotAllowed) {
		result.Error = `HTTP ` + strconv.Itoa(resp.StatusCode)
		return result
	}
	result.Reachable = true
	return result
}

// githubMirrorName 从前缀取主机名作为展示名。
func githubMirrorName(prefix string) string {
	parsed, err := url.Parse(prefix)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return prefix
	}
	return parsed.Host
}

// ClearGithubMirrorCache 清掉测速缓存（设置保存后调用）。
func ClearGithubMirrorCache() {
	githubMirrorCacheMu.Lock()
	githubMirrorCache = map[string]githubMirrorCacheEntry{}
	githubMirrorCacheMu.Unlock()
}
