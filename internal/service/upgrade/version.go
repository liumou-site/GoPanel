// version.go 语义化版本号解析与比较。
//
// 支持的写法：1.2.3 / v1.2.3 / V1.2.3 / 1.2.3-beta.1 / dev（非数字段按 0 处理）。
// 纯函数、无副作用，供版本检测与「是否需要升级」判定复用。
package upgrade

import (
	"strconv"
	"strings"
)

// CompareVersions 比较两个版本号：
//
//	1  => a 新于 b
//	0  => 相同
//	-1 => a 旧于 b
func CompareVersions(a, b string) int {
	va := parseVersion(a)
	vb := parseVersion(b)
	size := len(va)
	if len(vb) > size {
		size = len(vb)
	}
	for i := 0; i < size; i++ {
		var ai, bi int
		if i < len(va) {
			ai = va[i]
		}
		if i < len(vb) {
			bi = vb[i]
		}
		switch {
		case ai > bi:
			return 1
		case ai < bi:
			return -1
		}
	}
	return 0
}

// IsNewer 判断 candidate 是否新于 current（仅比较数值段，预发布后缀不影响结果；
// 通道内选择最新构建用，配合 preferVersion 的预发布偏向规则）
func IsNewer(candidate, current string) bool {
	return CompareVersions(candidate, current) > 0
}

// CompareRelease 预发布感知的发布版本比较（语义化版本规则）：
// 数值段分出高下即返回；数值相同时正式版新于预发布版，预发布版之间按后缀分段比较。
// 例如 1.2.3-beta.1 < 1.2.3-beta.2 < 1.2.3 < 1.2.4-beta.1。
//
//	1  => a 新于 b
//	0  => 相同
//	-1 => a 旧于 b
func CompareRelease(a, b string) int {
	switch numeric := CompareVersions(a, b); numeric {
	case 0:
		pa, pb := prereleaseOf(a), prereleaseOf(b)
		switch {
		case strings.Compare(pa, ``) == 0 && strings.Compare(pb, ``) == 0:
			return 0
		case strings.Compare(pa, ``) == 0:
			return 1 // 同数值版本：正式版新于预发布版
		case strings.Compare(pb, ``) == 0:
			return -1
		}
		return comparePrereleaseSuffix(pa, pb)
	default:
		return numeric
	}
}

// IsNewerRelease 判断 candidate 是否为比 current 更新的发布版本（预发布感知），
// 用于「是否提示更新」：从开发版切回稳定通道时，同数值的正式版
// （如 1.2.3）应被视为新于当前预发布（1.2.3-beta.1）
func IsNewerRelease(candidate, current string) bool {
	return CompareRelease(candidate, current) > 0
}

// Normalize 归一化版本号：去除 v/V 前缀与前后空白
func Normalize(version string) string {
	version = strings.TrimSpace(version)
	version = strings.TrimLeft(version, `vV`)
	return strings.TrimSpace(version)
}

// parseVersion 把版本号拆成数字片段（遇到非数字部分即截断）。
// 预发布后缀（如 1.2.3-beta.1 的 -beta.1）不参与数值比较——否则后缀里的
// 点分数字会被误当成更高位段（beta.1 > 1.2.3），其新旧关系由
// CompareRelease 按语义化版本规则处理后缀得出
func parseVersion(version string) []int {
	version = Normalize(version)
	if i := strings.Index(version, `-`); i >= 0 {
		version = version[:i]
	}
	parts := strings.Split(version, `.`)
	result := make([]int, 0, len(parts))
	for _, part := range parts {
		numStr := leadingDigits(part)
		if strings.Compare(numStr, ``) == 0 {
			break
		}
		n, err := strconv.Atoi(numStr)
		if err != nil {
			break
		}
		result = append(result, n)
	}
	if len(result) == 0 {
		return []int{0}
	}
	return result
}

// leadingDigits 返回字符串开头的连续数字部分
func leadingDigits(s string) string {
	for i, c := range s {
		if c < '0' || c > '9' {
			return s[:i]
		}
	}
	return s
}

// preferVersion 判断 candidate 是否应替代 current 成为该通道的最新版本：
// 数值新于 current 即替换；数值相同时仅开发通道偏向预发布构建
// （git 按字典序列出 refs，5.5.0-beta.1 → beta.2 这类预发布迭代数值相等，
// 需要再比较预发布后缀才能区分新旧）
func preferVersion(candidate, current string, dev bool) bool {
	switch CompareVersions(candidate, current) {
	case 1:
		return true
	case 0:
		if !dev {
			return false
		}
		candidatePre, currentPre := prereleaseOf(candidate), prereleaseOf(current)
		switch {
		case strings.Compare(candidatePre, ``) != 0 && strings.Compare(currentPre, ``) == 0:
			return true
		case strings.Compare(candidatePre, ``) != 0 && strings.Compare(currentPre, ``) != 0:
			return comparePrereleaseSuffix(candidatePre, currentPre) > 0
		}
	}
	return false
}

// prereleaseOf 取版本号的预发布后缀（不含连字符，如 1.2.3-beta.1 → beta.1）
func prereleaseOf(version string) string {
	if i := strings.Index(version, `-`); i >= 0 {
		return version[i+1:]
	}
	return ``
}

// comparePrereleaseSuffix 比较两个预发布后缀（形如 beta.2）：
// 按点分段，两段均为数字时按数值比较，否则按字典序；分段更多的一方更新。
//
//	1  => a 更新
//	0  => 相同
//	-1 => a 更旧
func comparePrereleaseSuffix(a, b string) int {
	pa := strings.Split(a, `.`)
	pb := strings.Split(b, `.`)
	size := len(pa)
	if len(pb) > size {
		size = len(pb)
	}
	for i := 0; i < size; i++ {
		if i >= len(pa) {
			return -1
		}
		if i >= len(pb) {
			return 1
		}
		result := comparePrereleaseSegment(pa[i], pb[i])
		if result != 0 {
			return result
		}
	}
	return 0
}

// comparePrereleaseSegment 比较单个预发布分段：均为数字按数值，否则按字典序
func comparePrereleaseSegment(a, b string) int {
	an, aErr := strconv.Atoi(a)
	bn, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		switch {
		case an > bn:
			return 1
		case an < bn:
			return -1
		}
		return 0
	case aErr == nil:
		return -1 // 数字段排在非数字段之前（与语义化版本的预发布规则一致）
	case bErr == nil:
		return 1
	}
	return strings.Compare(a, b)
}
