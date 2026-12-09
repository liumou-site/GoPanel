// store_binary_version_resolve.go 二进制应用地址里的版本段改写。
//
// 从 store_binary.go 拆出（单文件行数门禁 300 行）：这里只负责把商店描述里的
// 版本占位符 / 硬编码版本段解析成本次安装版本，安装执行链路仍留在 store_binary.go。
package service

import (
	"regexp"
	"strings"
)

// storeBinaryResolveVersion 把二进制地址里的版本解析为本次安装版本：唯一
// 占位符 ${STORE_APP_VERSION} 优先整体替换；无占位符但显式
// 选了 tag 时，把写死的描述版本段对齐到 tag（商店描述常落后于上游发布，不改写
// 会 404）。只替换数字核心、保留每处 v 前缀风格，ReplaceAll 覆盖多次出现。
// 与 ${ARCH} 同口径：只在安装计划里解析，应用描述原文保持模板不变。
func storeBinaryResolveVersion(value, specVersion, tagVersion string) string {
	if strings.Compare(value, ``) == 0 {
		return value
	}
	effective := specVersion
	if strings.Compare(tagVersion, ``) != 0 {
		effective = tagVersion
	}
	if strings.Contains(value, `${STORE_APP_VERSION}`) {
		return strings.ReplaceAll(value, `${STORE_APP_VERSION}`, effective)
	}
	// 无占位符：仅显式选中版本形 tag 且与描述不同时改写，避免 latest / dev 等
	// 非版本 tag 拼出 vlatest 畸形地址；未选 tag 时原样返回，行为向后兼容。
	base := strings.TrimPrefix(strings.TrimSpace(tagVersion), `v`)
	specBase := strings.TrimPrefix(specVersion, `v`)
	if !storeBinaryVersionLike(base) || strings.Compare(specBase, ``) == 0 || strings.Compare(base, specBase) == 0 {
		return value
	}
	// 通用版本段改写（其余出现处保留各自前缀风格）。按边界匹配，不能
	// strings.ReplaceAll：描述版本 1.2 若出现在 1.2.3 / 11.2 中会被误改成
	// 1.3 / 11.3，把上游地址改坏。
	value = replaceStoreVersionCore(value, specBase, base)
	// 发布归档的 download/<tag>/ 段是 Release 的真实 tag，必须逐字用平台 tag
	// （保留 v 前缀）。不能按「URL 原有风格」改写：share-go 描述写死 0.1.7（无 v），
	// 上游后来改用 v0.1.18 发版，按无 v 拼出的 0.1.18 归档在 CNB 根本不存在（404）。
	// 放在通用改写之后：此时下载段已是新核心号，直接换成带前缀的平台 tag 原文。
	return rewriteStoreReleaseDownloadTag(value, base, strings.TrimSpace(tagVersion))
}

// storeReleaseDownloadTagRe 匹配 Release 下载链接里的版本路径段：
// <host>/<owner>/<repo>/-/releases/download/<tag>/<asset>
// （GitHub 的 releases/download/<tag>/ 与 CNB 的 -/releases/download/<tag>/ 都覆盖）。
var storeReleaseDownloadTagRe = regexp.MustCompile(`(/releases/download/)([^/]+)(/)`)

// rewriteStoreReleaseDownloadTag 把下载路径里的版本段换成平台 tag 原文。
// 只有该段的核心号等于目标版本（带 / 不带 v 都认）时才换，避免误伤 latest 等滚动 tag。
func rewriteStoreReleaseDownloadTag(value, base, tagVersion string) string {
	tagVersion = strings.TrimSpace(tagVersion)
	if strings.Compare(tagVersion, ``) == 0 || strings.Compare(base, ``) == 0 {
		return value
	}
	return storeReleaseDownloadTagRe.ReplaceAllStringFunc(value, func(match string) string {
		parts := storeReleaseDownloadTagRe.FindStringSubmatch(match)
		if len(parts) != 4 || strings.Compare(strings.TrimPrefix(parts[2], `v`), base) != 0 {
			return match
		}
		return parts[1] + tagVersion + parts[3]
	})
}

// replaceStoreVersionCore 按版本段边界替换 old→new：old 前后不能紧邻
// 数字/字母/点（前面允许 v/V 前缀），避免把 1.2 从 1.2.3、11.2 中误替换。
// 保留下载地址中每处原有前缀风格（v1.2 仍为 v1.3，1.2 仍为 1.3）。
func replaceStoreVersionCore(value, old, new string) string {
	if strings.Compare(old, ``) == 0 {
		return value
	}
	var b strings.Builder
	search := 0
	for search < len(value) {
		rel := strings.Index(value[search:], old)
		if rel < 0 {
			b.WriteString(value[search:])
			break
		}
		start := search + rel
		end := start + len(old)
		b.WriteString(value[search:start])
		beforeOK := start == 0
		if start > 0 {
			before := value[start-1]
			beforeOK = before == 'v' || before == 'V' || !storeVersionIdentByte(before)
		}
		afterOK := end == len(value) || !storeVersionIdentByte(value[end])
		if beforeOK && afterOK {
			b.WriteString(new)
		} else {
			b.WriteString(old)
		}
		search = end
	}
	return b.String()
}

// storeVersionIdentByte 判断字节是否属于版本号连续片段（数字、字母、点）。
// - _ / 等分隔符不算，保证 app_1.2_linux 这类命名仍可整段替换。
func storeVersionIdentByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '.'
}

// storeBinaryVersionLike 报告去前缀后的 tag 是否以数字开头（形似版本号）；
// latest / dev / release-x 等非版本标签不参与硬编码版本段改写，避免拼出 vlatest。
func storeBinaryVersionLike(core string) bool {
	return len(core) > 0 && core[0] >= '0' && core[0] <= '9'
}
