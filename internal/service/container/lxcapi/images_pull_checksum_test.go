package lxcapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSHA256SUMS(t *testing.T) {
	sum := strings.Repeat(`ab`, 32)
	body := sum + "  rootfs.tar.xz\n" +
		strings.Repeat(`cd`, 32) + " *meta.tar.xz\n" +
		"garbage line\n" +
		"zzzz rootfs.squashfs\n"
	sums := parseSHA256SUMS(body)
	if got := sums[`rootfs.tar.xz`]; strings.Compare(got, strings.ToLower(sum)) != 0 {
		t.Fatalf(`rootfs 校验和解析错误: %q`, got)
	}
	if got := sums[`meta.tar.xz`]; strings.Compare(got, strings.Repeat(`cd`, 32)) != 0 {
		t.Fatalf(`meta 校验和解析错误: %q`, got)
	}
	if _, ok := sums[`rootfs.squashfs`]; ok {
		t.Fatal(`非法哈希不应入表`)
	}
}

func TestVerifyDownloaded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, `rootfs.tar.xz`)
	if err := os.WriteFile(path, []byte(`payload`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(`payload`))
	good := hex.EncodeToString(h[:])

	p := pullLogger{}
	// nil sums：镜像站未提供校验和，跳过。
	if err := verifyDownloaded(p, path, nil); err != nil {
		t.Fatalf(`nil sums 应跳过校验: %v`, err)
	}
	// 匹配通过。
	if err := verifyDownloaded(p, path, map[string]string{`rootfs.tar.xz`: good}); err != nil {
		t.Fatalf(`校验和匹配应通过: %v`, err)
	}
	// 不匹配拒绝。
	err := verifyDownloaded(p, path, map[string]string{`rootfs.tar.xz`: strings.Repeat(`0`, 64)})
	if err == nil || !strings.Contains(err.Error(), `不匹配`) {
		t.Fatalf(`校验和不匹配应拒绝: %v`, err)
	}
	// 缺条目拒绝。
	err = verifyDownloaded(p, path, map[string]string{`meta.tar.xz`: good})
	if err == nil || !strings.Contains(err.Error(), `不含`) {
		t.Fatalf(`SHA256SUMS 缺条目应拒绝: %v`, err)
	}
}

func TestPullHTTPClientRedirectPolicy(t *testing.T) {
	cl := pullHTTPClient()
	via := []*http.Request{httptest.NewRequest(http.MethodGet, `https://mirror.example/a`, nil)}
	// https -> http 降级拒绝。
	if err := cl.CheckRedirect(httptest.NewRequest(http.MethodGet, `http://mirror.example/b`, nil), via); err == nil {
		t.Fatal(`HTTPS 降级跳转应被拒绝`)
	}
	// https -> https 正常放行。
	if err := cl.CheckRedirect(httptest.NewRequest(http.MethodGet, `https://mirror.example/c`, nil), via); err != nil {
		t.Fatalf(`HTTPS 同级跳转应放行: %v`, err)
	}
	// 跳转次数上限。
	long := make([]*http.Request, 10)
	for i := range long {
		long[i] = httptest.NewRequest(http.MethodGet, `https://mirror.example/x`, nil)
	}
	if err := cl.CheckRedirect(httptest.NewRequest(http.MethodGet, `https://mirror.example/y`, nil), long); err == nil {
		t.Fatal(`超过跳转上限应报错`)
	}
}

func TestFetchSHA256SUMS(t *testing.T) {
	sum := strings.Repeat(`ab`, 32)
	mux := http.NewServeMux()
	mux.HandleFunc(`/build/SHA256SUMS`, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sum + "  rootfs.tar.xz\n"))
	})
	mux.HandleFunc(`/nosums/SHA256SUMS`, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc(`/broken/SHA256SUMS`, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	sums, err := fetchSHA256SUMS(context.Background(), ts.URL, `/build`)
	if err != nil || strings.Compare(sums[`rootfs.tar.xz`], sum) != 0 {
		t.Fatalf(`正常获取失败: sums=%v err=%v`, sums, err)
	}
	// 404 视为镜像站未提供：(nil, nil)。
	sums, err = fetchSHA256SUMS(context.Background(), ts.URL, `/nosums`)
	if err != nil || sums != nil {
		t.Fatalf(`404 应返回 (nil, nil): sums=%v err=%v`, sums, err)
	}
	// 其余 HTTP 错误上抛，不静默跳过校验。
	if _, err := fetchSHA256SUMS(context.Background(), ts.URL, `/broken`); err == nil {
		t.Fatal(`HTTP 500 应报错`)
	}
}
