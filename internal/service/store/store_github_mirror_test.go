// store_github_mirror_test.go 加速节点列表解析、去重与缓存的单测。
package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
)

// TestParseGithubMirrorList 纯文本逐行与 JSON 数组两种来源都支持。
func TestParseGithubMirrorList(t *testing.T) {
	plain := parseGithubMirrorList("# comment\n[github]\nhttps://a.example/\n\nhttps://b.example/\n")
	if len(plain) != 2 || strings.Compare(plain[0], `https://a.example/`) != 0 {
		t.Errorf("纯文本解析错误: %v", plain)
	}
	jsonList := parseGithubMirrorList(`[{"url":"https://c.example/"},{"prefix":"https://d.example/"}]`)
	if len(jsonList) != 2 || strings.Compare(jsonList[0], `https://c.example/`) != 0 {
		t.Errorf("JSON 对象数组解析错误: %v", jsonList)
	}
}

// TestGithubMirrorCandidates 动态节点与内置清单合并后去重，且不超过候选上限。
func TestGithubMirrorCandidates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "https://ghfast.top/\nhttps://dynamic.example/\n")
	}))
	defer srv.Close()
	cfg := settingsstore.DefaultGithubAccelSettings()
	cfg.MirrorAPIURL = srv.URL // fetchGithubMirrorAPI 直接吃 httptest 的 http 地址
	got := githubMirrorCandidates(context.Background(), *cfg)
	if len(got) == 0 || len(got) > githubMirrorMaxCandidates {
		t.Fatalf("候选数量异常: %v", got)
	}
	seen := map[string]bool{}
	for _, prefix := range got {
		if seen[prefix] {
			t.Errorf("候选重复: %s", prefix)
		}
		seen[prefix] = true
	}
	if !seen[`https://dynamic.example/`] || !seen[`https://ghfast.top/`] {
		t.Errorf("动态与内置节点都应保留: %v", got)
	}
}

// TestGithubMirrorCache 缓存未过期时返回副本，过期后失效。
func TestGithubMirrorCache(t *testing.T) {
	ClearGithubMirrorCache()
	key := `https://github.com/o/r/releases/download/v1/app.tar.gz|builtin|api`
	want := []settingsstore.MirrorProbeResult{{Name: `a`, Prefix: `https://a.example/`, Reachable: true}}
	githubMirrorCacheMu.Lock()
	githubMirrorCache[key] = githubMirrorCacheEntry{Results: want, ProbedAt: time.Now(), TTL: time.Minute}
	githubMirrorCacheMu.Unlock()
	got := cachedGithubMirrors(key, time.Minute)
	if len(got) != 1 || strings.Compare(got[0].Prefix, want[0].Prefix) != 0 {
		t.Fatalf("缓存命中失败: %v", got)
	}
	got[0].Prefix = `changed`
	if strings.Compare(cachedGithubMirrors(key, time.Minute)[0].Prefix, want[0].Prefix) != 0 {
		t.Fatal(`缓存应返回副本，避免被调用方改写`)
	}
	if cachedGithubMirrors(key, 0) != nil {
		t.Fatal(`TTL<=0 时缓存应失效`)
	}
}
