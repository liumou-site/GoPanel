// store_repo_tags_sort.go 版本 tag 的排序与形态判定。
//
// 版本形 tag（v 前缀 + 数字开头）按版本从新到旧排在前面，其余 tag（dev /
// latest 等流动标签）保持平台返回顺序排在后面 —— 安装向导默认选中列表第一条，
// 因此「最新发布的版本」就是排序后的首位。
//
// 同一核心版本有多个变体时（nginx 的 1.30.1 / 1.30.1-alpine / 1.30.1-otel），
// 纯版本号排在前面：用户要装的是 `nginx:1.30.1`，某个构建变体（otel / slim /
// alpine）不该占据「最新」的位置。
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
	// 核心版本相同（1.30.1 vs 1.30.1-alpine）：纯版本号优先，其余按后缀字典序，
	// 保证排序结果稳定可比（不同变体之间没有「谁更新」的语义）
	aCore, bCore := storeTagVersionCore(a.Name), storeTagVersionCore(b.Name)
	if strings.Compare(aCore, ``) != 0 && strings.Compare(aCore, bCore) == 0 {
		aSuffix, bSuffix := storeTagSuffix(a.Name, aCore), storeTagSuffix(b.Name, bCore)
		switch {
		case strings.Compare(aSuffix, bSuffix) == 0:
			return false
		case strings.Compare(aSuffix, ``) == 0:
			return true
		case strings.Compare(bSuffix, ``) == 0:
			return false
		}
		return aSuffix < bSuffix
	}
	return StoreVersionNewer(a.Name, b.Name)
}

// isStoreVersionTag 是否为版本形 tag：剥离 v/V 前缀后以数字段开头，且数字段
// 之后必须是分隔符（. - _ +）或结尾（如 v1.2.3、2024.01、1-alpine）。
// 只以数字开头还不够：redis 的 `32bit` / `32bit-buster` 是架构变体，把首段
// 数字当版本会让它排到 `8.2` 前面，最新版本反而被挤走。
func isStoreVersionTag(name string) bool {
	name = storeTagTrimPrefix(name)
	if strings.Compare(name, ``) == 0 || name[0] < '0' || name[0] > '9' {
		return false
	}
	end := 0
	for end < len(name) && name[end] >= '0' && name[end] <= '9' {
		end++
	}
	if end == len(name) {
		return true
	}
	switch name[end] {
	case '.', '-', '_', '+':
		return true
	default:
		return false
	}
}

// storeTagVersionCore 版本核心号：去掉 v/V 前缀后的前导「数字 + 点」片段
// （1.30.1-alpine → 1.30.1，v2.0.0-beta1 → 2.0.0，2024.01 → 2024.01）。
func storeTagVersionCore(name string) string {
	name = storeTagTrimPrefix(name)
	end := 0
	for end < len(name) && (name[end] >= '0' && name[end] <= '9' || name[end] == '.') {
		end++
	}
	return strings.TrimRight(name[:end], `.`)
}

// storeTagSuffix 核心号之后的变体后缀（1.30.1-alpine → -alpine，1.30.1 → 空串）。
func storeTagSuffix(name, core string) string {
	name = storeTagTrimPrefix(name)
	if strings.Compare(core, ``) == 0 || !strings.HasPrefix(name, core) {
		return ``
	}
	return name[len(core):]
}

// storeTagTrimPrefix 去掉 tag 的 v/V 前缀（其余内容原样保留）。
func storeTagTrimPrefix(name string) string {
	name = strings.TrimSpace(name)
	return strings.TrimPrefix(strings.TrimPrefix(name, `v`), `V`)
}
