// store_version_tag_limit.go 版本列表展示数量的取数口径（商店设置）。
package service

import (
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
)

// storeVersionTagLimit 版本列表展示数量（商店设置，单测可替换）。
// storeTagLimit=50 仍是上游 API 的拉取容量；返回给前端前按管理员设置收敛。
var storeVersionTagLimit = func() int {
	cfg := settingssvc.StoreSettingsGet()
	if cfg == nil {
		return settingsdata.DefaultStoreMaxVersionTags
	}
	return cfg.MaxVersionTags
}
