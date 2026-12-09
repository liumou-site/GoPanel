package lxcapi

// index_store.go LXC 镜像索引的本地同步与查询。
//
// 镜像站的 index-system 是一次性列出全部发行版/版本/架构/变体的清单（数万行），
// 每次拉取镜像都去打镜像站既慢又不稳定。这里把它整份落到宿主本地 JSON，
// 查询只在本地做（关键字、发行版、架构、变体、分页），只有真正拉取镜像时才
// 访问镜像站。

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// 索引文件的默认位置（与面板镜像目录同级的宿主路径）。
const defaultIndexFile = `/var/lib/gopanel/lxc-index.json`

// 索引相关默认值。
const (
	indexStaleAfter = 24 * time.Hour
	defaultPageSize = 20
	maxPageSize     = 200
)

// IndexEntry 一条镜像索引：一个发行版在某版本、架构、变体下的可拉取项。
type IndexEntry struct {
	Dist      string `json:"dist"`
	Release   string `json:"release"`
	Arch      string `json:"arch"`
	Variant   string `json:"variant"`
	Build     string `json:"build"`
	URL       string `json:"url"`
	Available bool   `json:"available"`
}

// IndexSnapshot 本地索引快照（整份落盘，查询时读内存/读文件）。
type IndexSnapshot struct {
	Mirror    string       `json:"mirror"`
	FetchedAt int64        `json:"fetched_at"`
	Count     int          `json:"count"`
	Items     []IndexEntry `json:"items"`
}

// IndexQuery 本地索引查询条件。
type IndexQuery struct {
	// Q 关键字，匹配发行版 / 版本 / 架构 / 变体，不区分大小写。
	Q string
	// Dist 发行版精确过滤。
	Dist string
	// Arch 架构精确过滤（amd64 / arm64 / i386 等）。
	Arch string
	// Variant 变体精确过滤（default / cloud 等）。
	Variant  string
	Page     int
	PageSize int
}

// IndexPage 分页查询结果。
type IndexPage struct {
	Mirror    string       `json:"mirror"`
	FetchedAt int64        `json:"fetched_at"`
	Count     int          `json:"count"`
	Total     int          `json:"total"`
	Page      int          `json:"page"`
	PageSize  int          `json:"page_size"`
	Stale     bool         `json:"stale"`
	Items     []IndexEntry `json:"items"`
}

// IndexFacets 索引的筛选维度，供前端做下拉选项。
type IndexFacets struct {
	Dists    []string `json:"dists"`
	Arches   []string `json:"arches"`
	Variants []string `json:"variants"`
}

// indexMu 串行化索引写入，避免并发同步写出半份文件。
var indexMu sync.Mutex

// indexFilePath 返回索引文件路径，可用 GOPANEL_LXC_INDEX_FILE 覆盖（测试用）。
func indexFilePath() string {
	if v := strings.TrimSpace(os.Getenv(`GOPANEL_LXC_INDEX_FILE`)); strings.Compare(v, ``) != 0 {
		return v
	}
	return defaultIndexFile
}

// LoadIndex 读取本地索引；文件不存在时返回空快照。
func LoadIndex() (IndexSnapshot, error) {
	snap := IndexSnapshot{}
	// #nosec G304 -- 路径来自固定位置或启动时的环境变量，不接受请求参数。
	data, err := os.ReadFile(indexFilePath())
	if err != nil {
		if os.IsNotExist(err) {
			return snap, nil
		}
		return snap, fmt.Errorf(`读取本地 LXC 索引失败: %w`, err)
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		return IndexSnapshot{}, fmt.Errorf(`解析本地 LXC 索引失败: %w`, err)
	}
	if snap.Items == nil {
		snap.Items = []IndexEntry{}
	}
	return snap, nil
}

// SyncIndex 从镜像站拉取全量索引并覆盖本地快照。
func SyncIndex(ctx context.Context, mirror string) (IndexSnapshot, error) {
	cleanURL, cleanHost, err := normalizePullMirror(mirror)
	if err != nil {
		return IndexSnapshot{}, err
	}
	indexMu.Lock()
	defer indexMu.Unlock()
	entries, err := fetchIndex(ctx, cleanURL)
	if err != nil {
		return IndexSnapshot{}, err
	}
	items := dedupeIndex(entries)
	if len(items) == 0 {
		return IndexSnapshot{}, fmt.Errorf(`镜像站返回的索引为空: %s`, cleanHost)
	}
	snap := IndexSnapshot{
		Mirror:    cleanHost,
		FetchedAt: time.Now().Unix(),
		Count:     len(items),
		Items:     items,
	}
	if err := writeIndexFile(snap); err != nil {
		return IndexSnapshot{}, err
	}
	return snap, nil
}

// dedupeIndex 按 dist/release/arch/variant 去重并稳定排序。
//
// 索引里同一组字段可能因多次构建出现多行（index-system.7 尤甚），
// 保留构建号最大的那条，保证列表里每个可拉取项只出现一次。
func dedupeIndex(entries []lxcIndexEntry) []IndexEntry {
	best := make(map[string]IndexEntry, len(entries))
	for _, e := range entries {
		if strings.Compare(e.Dist, ``) == 0 || strings.Compare(e.Release, ``) == 0 || strings.Compare(e.Arch, ``) == 0 {
			continue
		}
		variant := e.Variant
		if strings.Compare(variant, ``) == 0 {
			variant = `default`
		}
		key := strings.Join([]string{e.Dist, e.Release, e.Arch, variant}, `/`)
		entry := IndexEntry{
			Dist: e.Dist, Release: e.Release, Arch: e.Arch,
			Variant: variant, Build: e.Build, URL: e.URL, Available: true,
		}
		if old, ok := best[key]; ok && compareBuild(old.Build, entry.Build) >= 0 {
			continue
		}
		best[key] = entry
	}
	out := make([]IndexEntry, 0, len(best))
	for _, item := range best {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if strings.Compare(out[i].Dist, out[j].Dist) != 0 {
			return out[i].Dist < out[j].Dist
		}
		if strings.Compare(out[i].Release, out[j].Release) != 0 {
			return out[i].Release < out[j].Release
		}
		if strings.Compare(out[i].Arch, out[j].Arch) != 0 {
			return out[i].Arch < out[j].Arch
		}
		return out[i].Variant < out[j].Variant
	})
	return out
}

// compareBuild 比较两个构建号（形如 20240101_08:00 或纯数字），越大表示越新。
func compareBuild(a, b string) int {
	return strings.Compare(normalizeBuild(a), normalizeBuild(b))
}

func normalizeBuild(build string) string {
	var b strings.Builder
	for _, r := range build {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// writeIndexFile 原子写入索引文件（先写临时文件再 rename）。
func writeIndexFile(snap IndexSnapshot) error {
	path := indexFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf(`创建索引目录失败: %w`, err)
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf(`序列化索引失败: %w`, err)
	}
	tmp := path + `.tmp`
	// #nosec G306 G304 -- 宿主固定路径；0640 只允许 root 与同组读取。
	if err := os.WriteFile(tmp, data, 0o640); err != nil {
		return fmt.Errorf(`写入索引失败: %w`, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf(`提交索引失败: %w`, err)
	}
	return nil
}
