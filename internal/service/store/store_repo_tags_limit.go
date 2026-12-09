// store_repo_tags_limit.go 版本列表按商店设置收敛展示数量。
package service

import "strings"

// limitStoreRepoTags 按商店设置收敛展示数量（只用于返回前端，不修改入参）。
// 商店设置非正数时回退上游拉取上限 storeTagLimit。
// 容器镜像额外保留 latest：它不参与版本排序，容易被条数上限挤掉，但安装向导
// 需要始终能选到它。
func limitStoreRepoTags(result *StoreRepoTagsResult) *StoreRepoTagsResult {
	if result == nil {
		return nil
	}
	limit := storeVersionTagLimit()
	if limit <= 0 {
		limit = storeTagLimit
	}
	view := *result
	tags := view.Tags
	if len(tags) > limit {
		// 拷贝一份再截断：后面补 latest 时不能改写 result.Tags 的底层数组
		tags = append([]StoreRepoTag(nil), tags[:limit]...)
	}
	if strings.Compare(view.Source, storeTagSourceRegistry) == 0 && !storeTagsHaveLatest(tags) {
		latest := StoreRepoTag{Name: `latest`}
		if ref, ok := findStoreTag(result.Tags, `latest`); ok {
			latest = ref
		}
		tags = append(tags, latest)
	}
	view.Tags = tags
	if view.Tags == nil {
		view.Tags = []StoreRepoTag{}
	}
	return &view
}

// storeTagsHaveLatest 列表里是否已有 latest（大小写不敏感）。
func storeTagsHaveLatest(tags []StoreRepoTag) bool {
	_, ok := findStoreTag(tags, `latest`)
	return ok
}

// findStoreTag 按名称查找 tag（大小写不敏感），返回原条目以保留 sha/date。
func findStoreTag(tags []StoreRepoTag, name string) (StoreRepoTag, bool) {
	for _, tag := range tags {
		if strings.EqualFold(tag.Name, name) {
			return tag, true
		}
	}
	return StoreRepoTag{}, false
}
