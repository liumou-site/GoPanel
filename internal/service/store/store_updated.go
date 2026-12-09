// store_updated.go 应用「最后更新时间」的解析与回退。
//
// 取值优先级（高 → 低）：
//  1. 描述文件里声明的 updated（如 "2026-09-23"）；
//  2. 描述文件的修改时间：本地目录仓库取文件 mtime；
//     远端仓库取 HTTP Last-Modified（cnb.cool / GitHub raw 等静态直链会返回，
//     cnb 的 /-/git/raw 不返回，此时退到下一级）；
//  3. 索引文件的修改时间（同上）；
//  4. 本次同步时刻（保证界面上始终有一个可显示的时间）。
//
// 页面据此展示「最后更新」：卡片显示相对时间，详情显示精确日期。
package service

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// storeUpdatedLayouts 支持的 updated 写法（按顺序尝试解析）
var storeUpdatedLayouts = []string{
	`2006-01-02 15:04:05`,
	time.RFC3339,
	`2006-01-02T15:04:05`,
	`2006-01-02`,
	`2006/01/02`,
}

// parseStoreUpdated 解析描述中声明的更新时间；未声明或格式无法识别时返回 0
func parseStoreUpdated(value string) uint {
	text := strings.TrimSpace(value)
	if strings.Compare(text, ``) == 0 {
		return 0
	}
	for _, layout := range storeUpdatedLayouts {
		if parsed, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return util.ToUint(parsed.Unix())
		}
	}
	return 0
}

// resolveStoreUpdatedAt 按优先级解析应用的最后更新时间（返回 0 之外始终有值）
func resolveStoreUpdatedAt(spec *StoreAppSpec, fileTime, indexTime, now time.Time) uint {
	if spec.UpdatedAt > 0 {
		return spec.UpdatedAt
	}
	if ts := unixOrZero(fileTime); ts > 0 {
		return ts
	}
	if ts := unixOrZero(indexTime); ts > 0 {
		return ts
	}
	return util.ToUint(now.Unix())
}

// unixOrZero 零值时间返回 0，避免把零时间当成 1970 年写库
func unixOrZero(t time.Time) uint {
	if t.IsZero() {
		return 0
	}
	return util.ToUint(t.Unix())
}
