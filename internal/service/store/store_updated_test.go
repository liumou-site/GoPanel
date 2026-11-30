package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
)

// TestParseStoreUpdated 更新时间声明解析：支持多种写法，非法值返回 0
func TestParseStoreUpdated(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  uint
	}{
		{name: "日期", value: `2026-09-23`, want: uint(time.Date(2026, 9, 23, 0, 0, 0, 0, time.Local).Unix())},
		{name: "日期时间", value: `2026-09-23 10:30:00`, want: uint(time.Date(2026, 9, 23, 10, 30, 0, 0, time.Local).Unix())},
		{name: "RFC3339", value: `2026-09-23T10:30:00+08:00`, want: uint(time.Date(2026, 9, 23, 10, 30, 0, 0, time.FixedZone(`CST`, 8*3600)).Unix())},
		{name: "斜杠日期", value: `2026/09/23`, want: uint(time.Date(2026, 9, 23, 0, 0, 0, 0, time.Local).Unix())},
		{name: "空值", value: `   `, want: 0},
		{name: "非法值", value: `昨天`, want: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseStoreUpdated(c.value); got != c.want {
				t.Fatalf("解析 %q 应得 %d，实际 %d", c.value, c.want, got)
			}
		})
	}
}

// TestResolveStoreUpdatedAt 回退顺序：声明字段 > 描述文件时间 > 索引文件时间 > 同步时刻
func TestResolveStoreUpdatedAt(t *testing.T) {
	now := time.Date(2026, 9, 23, 12, 0, 0, 0, time.Local)
	fileTime := time.Date(2026, 9, 20, 0, 0, 0, 0, time.Local)
	indexTime := time.Date(2026, 9, 18, 0, 0, 0, 0, time.Local)

	declared := &StoreAppSpec{Updated: `2026-09-23`, UpdatedAt: parseStoreUpdated(`2026-09-23`)}
	if got := resolveStoreUpdatedAt(declared, fileTime, indexTime, now); got != declared.UpdatedAt {
		t.Fatalf("应优先取声明字段: %d", got)
	}
	plain := &StoreAppSpec{}
	if got := resolveStoreUpdatedAt(plain, fileTime, indexTime, now); got != uint(fileTime.Unix()) {
		t.Fatalf("应回退到描述文件时间: %d", got)
	}
	if got := resolveStoreUpdatedAt(plain, time.Time{}, indexTime, now); got != uint(indexTime.Unix()) {
		t.Fatalf("应回退到索引文件时间: %d", got)
	}
	if got := resolveStoreUpdatedAt(plain, time.Time{}, time.Time{}, now); got != uint(now.Unix()) {
		t.Fatalf("应回退到同步时刻: %d", got)
	}
}

// TestFetchStoreFileAbsoluteURL 索引条目可直接指向应用自注册文件的绝对地址
func TestFetchStoreFileAbsoluteURL(t *testing.T) {
	modTime := time.Date(2026, 9, 23, 9, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(`Last-Modified`, modTime.Format(http.TimeFormat))
		_, _ = w.Write([]byte("schema = \"gopanel.store/v1\"\n"))
	}))
	defer server.Close()

	repo := &storedata.Repo{URL: `https://example.com/store`, Enabled: `1`}
	repo.ApplyDefaults()
	raw, err := (&StoreService{}).fetchStoreFileAt(context.Background(), repo, server.URL+`/GoPanel.toml`, ``)
	if err != nil {
		t.Fatalf("按绝对地址拉取失败: %v", err)
	}
	if len(raw.Data) == 0 {
		t.Fatal("未取到文件内容")
	}
	if !raw.ModTime.Equal(modTime) {
		t.Fatalf("Last-Modified 解析不符: %s", raw.ModTime)
	}
}

// TestSyncRepoUpdatedAt 本地目录仓库同步：声明字段与文件时间两条路径都能落到 updated_at
func TestSyncRepoUpdatedAt(t *testing.T) {
	newStoreTestEnv(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(`Last-Modified`, time.Date(2026, 9, 21, 8, 0, 0, 0, time.UTC).Format(http.TimeFormat))
		_, _ = w.Write([]byte("schema = \"gopanel.store/v1\"\nident = \"ext\"\nname = \"Ext\"\nversion = \"1.0.0\"\n"))
	}))
	defer server.Close()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, `apps`), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	index := "schema = \"gopanel.store/v1\"\nname = \"测试商店\"\n" +
		"[[apps]]\nident = \"demo\"\nname = \"Demo\"\nfile = \"apps/demo.toml\"\n" +
		"[[apps]]\nident = \"ext\"\nname = \"Ext\"\nconfig_type = \"repository\"\nfile = \"" + server.URL + "/GoPanel.toml\"\n"
	if err := os.WriteFile(filepath.Join(dir, storeIndexFile), []byte(index), 0o644); err != nil {
		t.Fatalf("写索引失败: %v", err)
	}
	appTOM := "schema = \"gopanel.store/v1\"\nident = \"demo\"\nname = \"Demo\"\nversion = \"2.0.0\"\nupdated = \"2026-09-01\"\n"
	if err := os.WriteFile(filepath.Join(dir, `apps`, `demo.toml`), []byte(appTOM), 0o644); err != nil {
		t.Fatalf("写应用描述失败: %v", err)
	}

	repo := &storedata.Repo{Name: `本地测试商店`, URL: dir, Enabled: `1`}
	repo.ApplyDefaults()
	if _, err := (&StoreService{}).SyncRepo(repo); err != nil {
		t.Fatalf("同步失败: %v", err)
	}

	demoIdent, extIdent := `demo`, `ext`
	demo, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &demoIdent})
	if err != nil {
		t.Fatalf("查询 demo 失败: %v", err)
	}
	if want := parseStoreUpdated(`2026-09-01`); demo.UpdatedAt != want {
		t.Fatalf("声明字段应生效: got %d want %d", demo.UpdatedAt, want)
	}
	ext, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &extIdent})
	if err != nil {
		t.Fatalf("查询 ext 失败: %v", err)
	}
	if want := uint(time.Date(2026, 9, 21, 8, 0, 0, 0, time.UTC).Unix()); ext.UpdatedAt != want {
		t.Fatalf("应回退到 Last-Modified: got %d want %d", ext.UpdatedAt, want)
	}
}
