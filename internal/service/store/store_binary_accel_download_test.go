// store_binary_accel_download_test.go 加速下载的临时文件与回退单测。
package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
)

// TestStoreBinaryDownloadTry 成功下载后原子落到目标文件，失败不残留 .part。
func TestStoreBinaryDownloadTry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, `fail`) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprint(w, `archive-bytes`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	archive := filepath.Join(dir, `archive.tar.gz`)
	cfg := *settingsstore.DefaultGithubAccelSettings()
	p := accelDownloadParams{WorkDir: dir, Config: cfg}

	got, err := storeBinaryDownloadTry(accelTryParams{
		Ctx: context.Background(), Base: p, Archive: archive, Candidate: srv.URL + `/ok`,
	})
	if err != nil {
		t.Fatalf("下载应成功: %v", err)
	}
	data, err := os.ReadFile(got)
	if err != nil || strings.Compare(string(data), `archive-bytes`) != 0 {
		t.Errorf("归档内容错误: %q, err=%v", data, err)
	}
	entries, err := filepath.Glob(filepath.Join(dir, `*.part`))
	if err != nil || len(entries) != 0 {
		t.Errorf("成功后不应残留临时文件: %v, %v", entries, err)
	}

	if _, err = storeBinaryDownloadTry(accelTryParams{
		Ctx: context.Background(), Base: p, Archive: archive, Candidate: srv.URL + `/fail`,
	}); err == nil {
		t.Fatal(`404 应返回错误`)
	}
	entries, _ = filepath.Glob(filepath.Join(dir, `*.part`))
	if len(entries) != 0 {
		t.Errorf("失败后应清理临时文件: %v", entries)
	}
}

// TestGithubDownloadCandidates 镜像按测速排名在前，直连始终兜底且尝试数受限。
func TestGithubDownloadCandidates(t *testing.T) {
	ClearGithubMirrorCache()
	cfg := *settingsstore.DefaultGithubAccelSettings()
	target := `https://github.com/o/r/releases/download/v1/app.tar.gz`
	key := target + `|` + strings.Join(cfg.Mirrors, `,`) + `|` + cfg.MirrorAPIURL
	githubMirrorCacheMu.Lock()
	githubMirrorCache[key] = githubMirrorCacheEntry{
		Results: []settingsstore.MirrorProbeResult{
			{Prefix: `https://fast.example/`, LatencyMS: 10, Reachable: true},
			{Prefix: `https://slow.example/`, LatencyMS: 90, Reachable: true},
			{Prefix: `https://down.example/`, Reachable: false},
		},
		ProbedAt: time.Now(),
		TTL:      time.Minute,
	}
	githubMirrorCacheMu.Unlock()
	got := githubDownloadCandidates(context.Background(), target, cfg)
	if len(got) != 3 {
		t.Fatalf("期望 2 个可达镜像 + 直连，实际 %v", got)
	}
	if !strings.HasPrefix(got[0], `https://fast.example/`) || strings.Compare(got[len(got)-1], target) != 0 {
		t.Errorf("排序或直连兜底错误: %v", got)
	}
}
