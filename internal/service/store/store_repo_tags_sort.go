// store_repo_tags_sort.go 版本 tag 的排序与形态判定。
//
// 版本形 tag（v 前缀 + 数字开头）按版本从新到旧排在前面，其余 tag（dev /
// latest 等流动标签）保持平台返回顺序排在后面 —— 安装向导默认选中列表第一条，
// 因此「最新发布的版本」就是排序后的首位。
package service

import (
	"sort"
	"strings"
)

// sortStoreTags 版本形 tag 按版本从新到旧排序，其余流动标签保持原相对顺序靠后
func sortStoreTags(tags []StoreRepoTag) {
	sort.SliceStable(tags, func(i, j int) bool {
		return storeTagNewer(tags[i], tags[j])
	})
}

// storeTagNewer 判断 a 是否应排在 b 前面（版本形 tag 用 StoreVersionNewer 比较）。
func storeTagNewer(a, b StoreRepoTag) bool {
	aVersion, bVersion := isStoreVersionTag(a.Name), isStoreVersionTag(b.Name)
	switch {
	case aVersion && !bVersion:
		return true
	case !aVersion:
		return false
	case !bVersion:
		return false
	}
	return StoreVersionNewer(a.Name, b.Name)
}

// isStoreVersionTag 是否为版本形 tag：剥离 v/V 前缀后以数字开头（如 v1.2.3、2024.01）。
func isStoreVersionTag(name string) bool {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(strings.TrimPrefix(name, `v`), `V`)
	if name == `` {
		return false
	}
	return name[0] >= '0' && name[0] <= '9'
}
