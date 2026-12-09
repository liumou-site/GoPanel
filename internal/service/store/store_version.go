// store_version.go 应用版本比较（「可升级」判定）。
//
// 版本形如 "1.2.3" / "v2.11.4" / "1.2.3-beta1"：按点分段，逐段比较。
// 每段优先取前导数字按数值比较（10 > 9）；无前导数字的段按字符串比较；
// 段数多者视为更新（1.2.3.1 > 1.2.3）。仅用于商店「已安装版本 < 商店版本」
// 的粗略判定，不处理语义化版本 pre-release 的严格排序（如 1.2.3-beta1 应
// 低于 1.2.3 —— 商店中此类版本通常走不同渠道，由 channel 筛选区分）。
package service

import (
	"strconv"
	"strings"
)

// StoreVersionNewer 判断 latest 是否严格新于 current（相等或更旧返回 false）。
func StoreVersionNewer(latest, current string) bool {
	if strings.Compare(latest, current) == 0 {
		return false
	}
	ls, cs := storeVersionParts(latest), storeVersionParts(current)
	n := len(ls)
	if len(cs) > n {
		n = len(cs)
	}
	for i := 0; i < n; i++ {
		var l, c any
		okL, okC := false, false
		if i < len(ls) {
			l, okL = ls[i], true
		}
		if i < len(cs) {
			c, okC = cs[i], true
		}
		switch {
		case !okL && okC:
			// 最新版本已无更多段而当前版本还有（1.2 vs 1.2.1）→ 不新
			return false
		case okL && !okC:
			// 最新版本多出段（1.2.1 vs 1.2）→ 新
			return true
		}
		if storeComparePart(l, c) > 0 {
			return true
		}
		if storeComparePart(l, c) < 0 {
			return false
		}
	}
	return false
}

// storeVersionParts 拆分版本为比较段：剥离开头 v/V，按点分段并过滤空段；
// 每段若含前导数字则取数字部分（如 "4-beta1" → 数字 4 + 字符串段 "beta1"）。
func storeVersionParts(version string) []any {
	version = strings.TrimSpace(version)
	version = strings.TrimPrefix(version, `v`)
	version = strings.TrimPrefix(version, `V`)
	parts := strings.Split(version, `.`)
	segs := make([]any, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if strings.Compare(p, ``) == 0 {
			continue
		}
		segs = append(segs, storeVersionSegment(p)...)
	}
	return segs
}

// storeVersionSegment 单段解析：前导数字 → int64，余下（如有）→ 字符串段。
func storeVersionSegment(part string) []any {
	segs := make([]any, 0, 2)
	i := 0
	for i < len(part) && part[i] >= '0' && part[i] <= '9' {
		i++
	}
	if i > 0 {
		if n, err := strconv.ParseInt(part[:i], 10, 64); err == nil {
			segs = append(segs, n)
		}
	}
	if rest := strings.TrimSpace(part[i:]); strings.Compare(rest, ``) != 0 {
		segs = append(segs, rest)
	}
	if len(segs) == 0 {
		segs = append(segs, part)
	}
	return segs
}

// storeComparePart 比较两个版本段：数字段按数值，字符串段按字典序，
// 数字 vs 字符串视为数字更大。
func storeComparePart(a, b any) int {
	an, aIsNum := a.(int64)
	bn, bIsNum := b.(int64)
	switch {
	case aIsNum && bIsNum:
		switch {
		case an > bn:
			return 1
		case an < bn:
			return -1
		default:
			return 0
		}
	case aIsNum:
		return 1
	case bIsNum:
		return -1
	default:
		return strings.Compare(a.(string), b.(string))
	}
}
