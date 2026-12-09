// browse.go 目录浏览：列出子目录与文件（排序 / 过滤 / 隐藏文件开关）。
package file

import (
	"fmt"
	"os"
	"sort"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// maxDirEntries 单次列目录的最大条目数（防御超大目录把响应撑爆）。
const maxDirEntries = 5000

// List 浏览指定相对路径下的目录内容。
func (s *Service) List(p filedata.ListParams) (*filedata.DirView, error) {
	dir, err := s.Resolve(p.Path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf(`目录不存在: %v`, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf(`%s 不是目录`, displayPath(p.Path))
	}
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf(`读取目录失败: %v`, err)
	}
	rel := filedata.NormalizePath(p.Path)
	view := &filedata.DirView{
		Path:       rel,
		AbsPath:    dir,
		Parent:     filedata.ParentPath(rel),
		Name:       filedata.BaseName(rel),
		Root:       Root(),
		Entries:    make([]filedata.Entry, 0, len(items)),
		CanWrite:   writable(dir),
		CanExecute: info.Mode().Perm()&0o111 != 0,
	}
	keyword := strings.ToLower(strings.TrimSpace(p.Keyword))
	seen := 0
	for _, item := range items {
		if !p.ShowHidden && isHidden(item.Name()) {
			continue
		}
		if strings.Compare(keyword, ``) != 0 && !strings.Contains(strings.ToLower(item.Name()), keyword) {
			continue
		}
		childInfo, err := item.Info()
		if err != nil {
			continue // 读取失败（权限 / 断链）的条目跳过，不阻断整页
		}
		seen++
		if len(view.Entries) >= maxDirEntries {
			view.Truncated = true
			continue
		}
		view.Entries = append(view.Entries, entryOf(rel, dir, item.Name(), childInfo))
	}
	sortEntries(view.Entries, p.SortBy, p.Desc)
	for _, e := range view.Entries {
		if strings.Compare(e.Kind, filedata.KindDir) == 0 {
			view.DirCount++
			continue
		}
		view.FileCount++
	}
	view.Total = seen
	return view, nil
}

// isHidden 是否隐藏文件（以 . 开头的 Unix 约定）。
func isHidden(name string) bool {
	return strings.HasPrefix(name, `.`) && strings.Compare(name, `.`) != 0 && strings.Compare(name, `..`) != 0
}

// sortEntries 按字段排序：目录恒在前，其后按 name / size / mod_time。
func sortEntries(entries []filedata.Entry, sortBy string, desc bool) {
	sort.SliceStable(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		if (strings.Compare(left.Kind, filedata.KindDir) == 0) != (strings.Compare(right.Kind, filedata.KindDir) == 0) {
			return strings.Compare(left.Kind, filedata.KindDir) == 0 // 目录恒在前，不随排序方向翻转
		}
		return lessEntry(left, right, sortBy, desc)
	})
}

// lessEntry 比较两个同类目录项（desc 为真表示降序）。
//
// 降序用 compareEntry 的逆序，而不是 `!less`：后者在「两项相等」时同样返回
// true，会破坏比较函数的严格弱序（sort 依赖它保证结果稳定），且排序字段
// 取相同值时会对列表顺序造成不可预期的抖动。
func lessEntry(left, right filedata.Entry, sortBy string, desc bool) bool {
	if desc {
		return compareEntry(right, left, sortBy)
	}
	return compareEntry(left, right, sortBy)
}

// compareEntry 按字段比较两个目录项（默认按名称，不区分大小写）。
//
// 未知的 sortBy（前端未传 / 传了不支持的字段）一律按名称排序：此前会静默
// 落到名称比较，但与 desc 取反叠加后表现为「升序请求按名称降序」。
func compareEntry(left, right filedata.Entry, sortBy string) bool {
	switch sortBy {
	case `size`:
		if left.Size != right.Size {
			return left.Size < right.Size
		}
	case `mod_time`:
		if !left.ModTime.Equal(right.ModTime) {
			return left.ModTime.Before(right.ModTime)
		}
	}
	return strings.ToLower(left.Name) < strings.ToLower(right.Name)
}

// displayPath 展示用路径（主根显示 /；绝对形态原样显示）。
func displayPath(rel string) string {
	normalized := filedata.NormalizePath(rel)
	if strings.Compare(normalized, ``) == 0 || strings.Compare(normalized, `/`) == 0 {
		return `/`
	}
	if filedata.IsAbsPath(normalized) {
		return normalized
	}
	return `/` + normalized
}
