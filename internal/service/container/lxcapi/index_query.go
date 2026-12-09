package lxcapi

// index_query.go 本地索引的查询：过滤、分页与筛选维度。
//
// 拆分原因：index_store.go 负责索引的“存取与同步”，本文件只负责“查”，
// 两块都是独立的一件事，各自读起来都不长。

import (
	"sort"
	"strings"
	"time"
)

// SearchIndex 在本地索引上做过滤 + 分页查询。
func SearchIndex(q IndexQuery) (IndexPage, error) {
	snap, err := LoadIndex()
	if err != nil {
		return IndexPage{}, err
	}
	page := IndexPage{
		Mirror: snap.Mirror, FetchedAt: snap.FetchedAt, Count: snap.Count,
		Page: clampPage(q.Page), PageSize: clampPageSize(q.PageSize),
		Items: []IndexEntry{},
		Stale: snap.FetchedAt == 0 ||
			time.Since(time.Unix(snap.FetchedAt, 0)) > indexStaleAfter,
	}
	matched := filterIndex(snap.Items, q)
	page.Total = len(matched)
	start := (page.Page - 1) * page.PageSize
	if start > len(matched) {
		start = len(matched)
	}
	end := start + page.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	page.Items = matched[start:end]
	return page, nil
}

// LoadFacets 汇总可选发行版 / 架构 / 变体，供前端下拉筛选。
func LoadFacets() (IndexFacets, error) {
	snap, err := LoadIndex()
	if err != nil {
		return IndexFacets{}, err
	}
	set := struct {
		dists, arches, variants map[string]bool
	}{map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for _, item := range snap.Items {
		set.dists[item.Dist] = true
		set.arches[item.Arch] = true
		set.variants[item.Variant] = true
	}
	return IndexFacets{
		Dists: sortedKeys(set.dists), Arches: sortedKeys(set.arches), Variants: sortedKeys(set.variants),
	}, nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// filterIndex 按查询条件过滤，返回按发行版/版本/架构排序的结果。
func filterIndex(items []IndexEntry, q IndexQuery) []IndexEntry {
	kw := strings.ToLower(strings.TrimSpace(q.Q))
	dist := strings.ToLower(strings.TrimSpace(q.Dist))
	arch := strings.ToLower(strings.TrimSpace(q.Arch))
	variant := strings.ToLower(strings.TrimSpace(q.Variant))
	out := make([]IndexEntry, 0, len(items))
	for _, item := range items {
		if strings.Compare(dist, ``) != 0 && strings.Compare(strings.ToLower(item.Dist), dist) != 0 {
			continue
		}
		if strings.Compare(arch, ``) != 0 && strings.Compare(strings.ToLower(item.Arch), arch) != 0 {
			continue
		}
		if strings.Compare(variant, ``) != 0 && strings.Compare(strings.ToLower(item.Variant), variant) != 0 {
			continue
		}
		if strings.Compare(kw, ``) != 0 && !indexMatch(item, kw) {
			continue
		}
		out = append(out, item)
	}
	return out
}

// indexMatch 多空格关键字按“全部命中”处理：debian bookworm 这类组合更好用。
func indexMatch(item IndexEntry, kw string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		item.Dist, item.Release, item.Arch, item.Variant, item.Build,
	}, ` `))
	for _, token := range strings.Fields(kw) {
		if !strings.Contains(haystack, token) {
			return false
		}
	}
	return true
}

func clampPage(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

func clampPageSize(size int) int {
	if size <= 0 {
		return defaultPageSize
	}
	if size > maxPageSize {
		return maxPageSize
	}
	return size
}
