package lxcapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withIndexFile 把索引文件指向临时路径，测试结束回收。
func withIndexFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), `lxc-index.json`)
	t.Setenv(`GOPANEL_LXC_INDEX_FILE`, path)
	return path
}

func TestDedupeIndexKeepsNewestBuild(t *testing.T) {
	entries := []lxcIndexEntry{
		{Dist: `alpine`, Release: `3.21`, Arch: `amd64`, Variant: `default`, Build: `20240101_08:00`, URL: `a`},
		{Dist: `alpine`, Release: `3.21`, Arch: `amd64`, Variant: `default`, Build: `20250601_08:00`, URL: `b`},
		{Dist: `alpine`, Release: `3.21`, Arch: `arm64`, Variant: `default`, Build: `20250601_08:00`, URL: `c`},
		{Dist: `ubuntu`, Release: `24.04`, Arch: `amd64`, Variant: ``, Build: `20250505`, URL: `d`},
	}
	items := dedupeIndex(entries)
	if len(items) != 3 {
		t.Fatalf(`应按 dist/release/arch 去重为 3 条，实际 %d: %+v`, len(items), items)
	}
	if strings.Compare(items[0].Dist, `alpine`) != 0 || strings.Compare(items[0].Build, `20250601_0800`) != 0 && strings.Compare(items[0].Build, `20250601_08:00`) != 0 {
		t.Fatalf(`应保留最新构建: %+v`, items[0])
	}
	if strings.Compare(items[0].URL, `b`) != 0 {
		t.Fatalf(`最新构建的 URL 应被保留: %+v`, items[0])
	}
	last := items[len(items)-1]
	if strings.Compare(last.Dist, `ubuntu`) != 0 || strings.Compare(last.Variant, `default`) != 0 {
		t.Fatalf(`空变体应规范为 default: %+v`, last)
	}
}

func TestSearchIndexFilterAndPaginate(t *testing.T) {
	path := withIndexFile(t)
	snap := IndexSnapshot{Mirror: `mirrors.sdu.edu.cn/lxc-images`, FetchedAt: 1700000000, Count: 5, Items: []IndexEntry{
		{Dist: `alpine`, Release: `3.21`, Arch: `amd64`, Variant: `default`, Build: `1`, Available: true},
		{Dist: `alpine`, Release: `3.20`, Arch: `arm64`, Variant: `default`, Build: `2`, Available: true},
		{Dist: `debian`, Release: `12`, Arch: `amd64`, Variant: `default`, Build: `3`, Available: true},
		{Dist: `debian`, Release: `12`, Arch: `amd64`, Variant: `cloud`, Build: `4`, Available: true},
		{Dist: `ubuntu`, Release: `24.04`, Arch: `amd64`, Variant: `default`, Build: `5`, Available: true},
	}}
	if err := writeIndexFile(snap); err != nil {
		t.Fatalf(`写入索引失败: %v`, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf(`索引文件未落盘: %v`, err)
	}

	page, err := SearchIndex(IndexQuery{Q: `ALP`, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf(`关键字搜索应命中 2 条，实际 total=%d items=%+v`, page.Total, page.Items)
	}

	page, err = SearchIndex(IndexQuery{Dist: `debian`, Arch: `amd64`, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf(`debian/amd64 应命中 2 条，实际 %d`, page.Total)
	}

	page, err = SearchIndex(IndexQuery{Variant: `cloud`})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || strings.Compare(page.Items[0].Dist, `debian`) != 0 {
		t.Fatalf(`cloud 变体过滤不正确: %+v`, page.Items)
	}

	page, err = SearchIndex(IndexQuery{Page: 2, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 5 || len(page.Items) != 2 || page.Page != 2 {
		t.Fatalf(`分页结果不正确: total=%d page=%d items=%d`, page.Total, page.Page, len(page.Items))
	}

	empty, err := SearchIndex(IndexQuery{Q: `no-such-dist`})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf(`无命中应返回空列表: %+v`, empty)
	}
}

func TestSearchIndexWithoutFileIsStale(t *testing.T) {
	withIndexFile(t)
	page, err := SearchIndex(IndexQuery{})
	if err != nil {
		t.Fatalf(`缺少索引文件不应报错: %v`, err)
	}
	if !page.Stale || page.Count != 0 || len(page.Items) != 0 {
		t.Fatalf(`无索引时应标记 stale 且为空: %+v`, page)
	}
}

func TestLoadFacets(t *testing.T) {
	withIndexFile(t)
	snap := IndexSnapshot{Mirror: `m`, FetchedAt: 1700000000, Count: 3, Items: []IndexEntry{
		{Dist: `alpine`, Arch: `amd64`, Variant: `default`},
		{Dist: `debian`, Arch: `arm64`, Variant: `cloud`},
		{Dist: `alpine`, Arch: `amd64`, Variant: `cloud`},
	}}
	if err := writeIndexFile(snap); err != nil {
		t.Fatal(err)
	}
	facets, err := LoadFacets()
	if err != nil {
		t.Fatal(err)
	}
	if len(facets.Dists) != 2 || strings.Compare(facets.Dists[0], `alpine`) != 0 || strings.Compare(facets.Dists[1], `debian`) != 0 {
		t.Fatalf(`发行版维度不正确: %+v`, facets.Dists)
	}
	if len(facets.Arches) != 2 || len(facets.Variants) != 2 {
		t.Fatalf(`架构/变体维度不正确: %+v`, facets)
	}
}
