// store_app_latest_version.go 应用市场卡片的版本展示口径。
//
// 卡片版本优先展示平台实际返回的最新版本（store_app_tag 每日快照），
// 清单里的 version 只作为快照缺失 / 描述变更 / 平台不可读时的兜底。
// 卡片读取只查本地快照，不在这里触发远端请求；冷缓存由每日同步或安装向导弹窗
// 的既有刷新链路补齐。
package service

import (
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapptagrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapptag"
)

// storeAppTagSnapshotMap 一次取回全部版本快照，按 repo#ident#type 建索引。
// 列表页应用较多时避免逐卡片查询数据库；失败时返回空映射，卡片回退清单版本。
func storeAppTagSnapshotMap() map[string]*storedata.AppTag {
	snapshots := map[string]*storedata.AppTag{}
	rows, err := storeapptagrepo.New().ListAll()
	if err != nil {
		return snapshots
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		snapshots[storeAppTagSnapshotIndexKey(row.RepoKey, row.Ident, row.Type)] = row
	}
	return snapshots
}

// storeAppTagSnapshotIndexKey 快照索引键（与 store_app_tag 唯一键同口径）。
func storeAppTagSnapshotIndexKey(repoKey, ident, typ string) string {
	return repoKey + `#` + ident + `#` + strings.TrimSpace(typ)
}

// storeAppLatestVersion 从快照取平台最新版本 tag。
// 只接受与当前应用描述匹配的快照：描述变更后旧 tag 可能已指向别的镜像 / 仓库。
// 返回值保留平台 tag 原文（可能带 v 前缀），无可用平台数据时返回空串。
func storeAppLatestVersion(app *storedata.App, spec *StoreAppSpec, snapshot *storedata.AppTag) string {
	if app == nil || spec == nil || snapshot == nil {
		return ``
	}
	if strings.Compare(snapshot.SpecHash, storeAppTagSpecHash(app)) != 0 {
		return ``
	}
	if strings.Compare(strings.TrimSpace(snapshot.Source), ``) == 0 {
		// Source 为空表示从未成功取到平台数据（失败占位快照），不能当最新版本。
		return ``
	}
	result := storeAppTagResultFromSnapshot(snapshot)
	if result == nil {
		return ``
	}
	// 快照入库时已排序；这里再排一次，防止历史数据或手工写入的顺序漂移。
	sortStoreTags(result.Tags)
	return firstStoreVersionTagName(result.Tags)
}

// storeAppLatestVersionFromMap 列表页按应用安装类型从批量快照中取最新版本。
func storeAppLatestVersionFromMap(app *storedata.App, spec *StoreAppSpec, snapshots map[string]*storedata.AppTag) string {
	if app == nil || spec == nil {
		return ``
	}
	typ := storeAppVersionType(app, spec, ``)
	return storeAppLatestVersion(app, spec, snapshots[storeAppTagSnapshotIndexKey(app.RepoKey, app.Ident, typ)])
}
