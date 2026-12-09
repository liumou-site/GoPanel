// 已安装列表的筛选与排序：可落库的条件已在仓储层下发 SQL，
// 这里只处理「必须先实时探测才知道」的部分（运行状态 / 可升级）。
package service

import (
	"sort"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// installedRunStateFilters 运行状态筛选的可选值。
// docker 应用的探测结果可能是 starting / unhealthy，这两类在语义上都属于
// 「有容器在跑但还没好」——归入 running 组，让用户筛「运行中」时看得全，
// 否则这两个状态的应用会在任何筛选下都查不到。
var installedRunStateFilters = map[string][]string{
	`running`: {`running`, `starting`, `unhealthy`},
	`stopped`: {`stopped`},
	`failed`:  {`failed`},
	`missing`: {`missing`},
	`unknown`: {`unknown`},
}

// installedRunStateGroup 把探测到的实际状态归入筛选用的一组状态名。
func installedRunStateGroup(state string) string {
	switch state {
	case `starting`, `unhealthy`:
		return `running`
	case ``:
		return `unknown`
	default:
		return state
	}
}

// matchInstalledRunState 判断运行状态是否命中筛选（nil / 无法识别的值恒为 true：
// 传了看不懂的状态名不该把列表清空，宁可不筛）。
func matchInstalledRunState(query *storedata.InstalledQueryRequest, state string) bool {
	if query == nil || query.RunState == nil {
		return true
	}
	allowed, ok := installedRunStateFilters[*query.RunState]
	if !ok {
		return true
	}
	group := installedRunStateGroup(state)
	for _, item := range allowed {
		if strings.Compare(item, group) == 0 {
			return true
		}
	}
	return false
}

// filterInstalledView 按需实时探测的筛选条件精筛视图（就地过滤，保持原顺序）。
func filterInstalledView(views []*storedata.InstalledView, query *storedata.InstalledQueryRequest) []*storedata.InstalledView {
	if query == nil {
		return views
	}
	out := make([]*storedata.InstalledView, 0, len(views))
	for _, view := range views {
		if !matchInstalledRunState(query, view.RunState) {
			continue
		}
		if query.Upgradable != nil && *query.Upgradable && !view.Upgradable {
			continue
		}
		out = append(out, view)
	}
	return out
}

// sortInstalledViews 按排序方式对视图排序，必须发生在分页之前。
// 每种排序都带三级确定键（主键排序 → 应用名忽略大小写 → 标识），
// 同刻 / 同名时顺序也稳定，翻页不会出现同一条记录跳页或漏显。
func sortInstalledViews(views []*storedata.InstalledView, mode string) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case storedata.StoreInstalledSortName:
		sort.SliceStable(views, func(i, j int) bool {
			return installedNameLess(views[i], views[j])
		})
	case storedata.StoreInstalledSortUpgraded:
		sort.SliceStable(views, func(i, j int) bool {
			if views[i].Upgradable != views[j].Upgradable {
				return views[i].Upgradable
			}
			return installedNewer(views[i], views[j])
		})
	default:
		// 空串与 installed 一致：安装时间倒序，也是历史默认顺序
		sort.SliceStable(views, func(i, j int) bool {
			return installedNewer(views[i], views[j])
		})
	}
}

// installedNameLess 应用名升序（忽略大小写），同名时按标识、再按 ID 兜底。
func installedNameLess(a, b *storedata.InstalledView) bool {
	left, right := installedSortName(a), installedSortName(b)
	if strings.Compare(left, right) != 0 {
		return left < right
	}
	if strings.Compare(a.Ident, b.Ident) != 0 {
		return a.Ident < b.Ident
	}
	return a.Id < b.Id
}

// installedNewer 安装时间倒序：同刻按名称升序，再按 ID 倒序兜底。
func installedNewer(a, b *storedata.InstalledView) bool {
	if a.InstalledAt != b.InstalledAt {
		return a.InstalledAt > b.InstalledAt
	}
	if strings.Compare(installedSortName(a), installedSortName(b)) != 0 {
		return installedNameLess(a, b)
	}
	return a.Id > b.Id
}

// installedSortName 排序用的展示名：应用名缺失时退回标识，避免空名挤在一起。
func installedSortName(view *storedata.InstalledView) string {
	name := strings.TrimSpace(view.AppName)
	if strings.Compare(name, ``) == 0 {
		name = strings.TrimSpace(view.Ident)
	}
	return strings.ToLower(name)
}

// pageInstalledViews 按页码截取视图（page 从 1 起，越界返回空切片）。
func pageInstalledViews(views []*storedata.InstalledView, page, size int) []*storedata.InstalledView {
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = storedata.DefaultAppPageSize
	}
	start := (page - 1) * size
	if start >= len(views) {
		return []*storedata.InstalledView{}
	}
	end := start + size
	if end > len(views) {
		end = len(views)
	}
	return views[start:end]
}
