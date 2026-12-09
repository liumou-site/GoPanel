// store_sort_updated.go 应用商店列表「按更新时间」排序（sort=updated）。
//
// 为什么放在服务层做、而不是交给仓储层 `ORDER BY updated_at`：
// 列表的 keyword / type / upgradable 过滤与关键字匹配都在服务层内存里完成，
// 排序必须发生在**过滤之后、分页之前**，否则排到的是一批随后会被筛掉的行。
//
// updated_at 来自应用描述的 updated 字段（解析失败时依次回退描述文件时间、
// 索引文件时间、同步时刻，见 resolveStoreUpdatedAt），恒非 0，可直接比较。
package service

import (
	"sort"
	"strings"
)

// sortViewsByUpdated 按最后更新时间倒序（新在前）；更新时间相同按名称升序
// （忽略大小写，同字母大小写再按原串），名称也相同再按标识升序
// —— 多级键保证顺序完全确定，翻页不会抖动。
func sortViewsByUpdated(views []*StoreAppView) {
	if len(views) < 2 {
		return
	}
	sort.SliceStable(views, func(i, j int) bool {
		if views[i].UpdatedAt != views[j].UpdatedAt {
			return views[i].UpdatedAt > views[j].UpdatedAt
		}
		left, right := strings.ToLower(views[i].Name), strings.ToLower(views[j].Name)
		if strings.Compare(left, right) != 0 {
			return left < right
		}
		if strings.Compare(views[i].Name, views[j].Name) != 0 {
			return views[i].Name < views[j].Name
		}
		return views[i].Ident < views[j].Ident
	})
}
