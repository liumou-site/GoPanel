// store_app_tag_snapshot.go 应用版本 tag 快照的读写（表 store_app_tag）。
//
// 安装向导的版本列表与「最后一次更新日期」都来自这里；远端取数只在三种情况
// 发生：本地没有快照、快照过期（超过每日同步周期）、用户手动点「刷新版本」，
// 或者应用描述变了（镜像 / 仓库地址变更后旧 tag 不再可信）。同步失败不丢数据：
// 只更新尝试时间与原因，继续用上一次成功的 tag 列表。
package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapptagrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapptag"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// StoreAppTagSyncInterval 版本 tag 快照的每日同步周期（到期才重新取数）。
const StoreAppTagSyncInterval = 24 * time.Hour

// storeAppTagSpecHash 应用描述摘要：描述里的镜像 / 仓库地址变了，旧快照即失效
// （只认 Spec 原文，改标题之类的元数据也会重取一次，宁可多一次请求也不错版本）。
func storeAppTagSpecHash(app *storedata.App) string {
	if app == nil {
		return ``
	}
	sum := sha256.Sum256([]byte(app.Spec))
	return hex.EncodeToString(sum[:])
}

// storeAppTagSnapshotKey 快照的定位条件（仓库 + 标识 + 安装类型）。
func storeAppTagSnapshotKey(app *storedata.App, typ string) *storedata.AppTagQueryRequest {
	if app == nil {
		return nil
	}
	repoKey, ident, installType := app.RepoKey, app.Ident, strings.TrimSpace(typ)
	return &storedata.AppTagQueryRequest{RepoKey: &repoKey, Ident: &ident, Type: &installType}
}

// storeAppTagSnapshotGet 读快照；不存在返回 nil（不把未命中当错误）。
func storeAppTagSnapshotGet(app *storedata.App, typ string) *storedata.AppTag {
	query := storeAppTagSnapshotKey(app, typ)
	if query == nil {
		return nil
	}
	snapshot, err := storeapptagrepo.New().GetBy(query)
	if err != nil {
		return nil
	}
	return snapshot
}

// storeAppTagSnapshotFresh 快照是否可直接展示：同一份应用描述、且在同步周期内
// 尝试过（失败也算——失败后一小时内的每次进页面重试只会让用户一直等超时）。
func storeAppTagSnapshotFresh(snapshot *storedata.AppTag, app *storedata.App, now time.Time) bool {
	if snapshot == nil || snapshot.AttemptAt == 0 {
		return false
	}
	if strings.Compare(snapshot.SpecHash, storeAppTagSpecHash(app)) != 0 {
		return false
	}
	return now.Sub(time.Unix(util.ToInt64(snapshot.AttemptAt), 0)) < StoreAppTagSyncInterval
}

// storeAppTagResultFromSnapshot 把快照还原成版本列表结果（含最后更新时间与失败原因）。
func storeAppTagResultFromSnapshot(snapshot *storedata.AppTag) *StoreRepoTagsResult {
	if snapshot == nil {
		return nil
	}
	tags := make([]StoreRepoTag, 0, snapshot.TagCount)
	if strings.Compare(strings.TrimSpace(snapshot.Tags), ``) != 0 {
		_ = json.Unmarshal([]byte(snapshot.Tags), &tags)
	}
	return &StoreRepoTagsResult{
		Platform:  snapshot.Platform,
		Source:    snapshot.Source,
		Tags:      tags,
		Warning:   snapshot.Warning,
		UpdatedAt: util.ToInt64(snapshot.SyncedAt),
	}
}

// storeAppTagSnapshotSave 写入一次同步结果并返回落库后的快照。
// 失败（fetchErr 非空或结果不可用）时保留上一次成功的 tag 列表与描述摘要，
// 只记录这次尝试时间与原因，避免上游抖动把可用列表清空。
func storeAppTagSnapshotSave(app *storedata.App, typ string, result *StoreRepoTagsResult, fetchErr error) *storedata.AppTag {
	if app == nil || strings.Compare(strings.TrimSpace(app.RepoKey), ``) == 0 || strings.Compare(strings.TrimSpace(app.Ident), ``) == 0 {
		return nil
	}
	now := time.Now().Unix()
	snapshot := &storedata.AppTag{
		RepoKey:   app.RepoKey,
		Ident:     app.Ident,
		Type:      strings.TrimSpace(typ),
		SpecHash:  storeAppTagSpecHash(app),
		AttemptAt: util.ToUint(now),
	}
	if fetchErr == nil && result != nil {
		snapshot.Platform = result.Platform
		snapshot.Source = result.Source
		snapshot.TagCount = len(result.Tags)
		snapshot.SyncedAt = util.ToUint(now)
		if data, err := json.Marshal(result.Tags); err == nil {
			snapshot.Tags = string(data)
		}
	} else {
		// 失败：沿用旧快照的可用数据（平台 / 来源 / tags / 成功时间 / 描述摘要）
		if old := storeAppTagSnapshotGet(app, typ); old != nil {
			snapshot.SpecHash = old.SpecHash
			snapshot.Platform = old.Platform
			snapshot.Source = old.Source
			snapshot.Tags = old.Tags
			snapshot.TagCount = old.TagCount
			snapshot.SyncedAt = old.SyncedAt
		}
		snapshot.Warning = storeAppTagFetchReason(fetchErr, result)
	}
	if err := storeapptagrepo.New().Upsert(snapshot); err != nil {
		return nil
	}
	return snapshot
}

// storeAppTagFetchReason 失败原因文案（结果自带 warning 时优先用它）。
func storeAppTagFetchReason(fetchErr error, result *StoreRepoTagsResult) string {
	if fetchErr != nil {
		return fetchErr.Error()
	}
	if result != nil && strings.Compare(strings.TrimSpace(result.Warning), ``) != 0 {
		return result.Warning
	}
	return `平台暂未返回可用的版本 tag`
}

// storeAppTagSnapshotView 快照 → 前端视图：按商店设置截断展示数量。
func storeAppTagSnapshotView(snapshot *storedata.AppTag) *StoreRepoTagsResult {
	full := storeAppTagResultFromSnapshot(snapshot)
	if full == nil {
		return nil
	}
	return limitStoreRepoTags(full)
}

// storeAppTagSnapshotWarn 给快照结果追加提示（保留原有原因）：
// 过期 / 取数失败的场景要让用户知道列表是旧的，以及可以手动刷新。
func storeAppTagSnapshotWarn(result *StoreRepoTagsResult, reason string) *StoreRepoTagsResult {
	if result == nil || strings.Compare(strings.TrimSpace(reason), ``) == 0 {
		return result
	}
	if strings.Compare(strings.TrimSpace(result.Warning), ``) == 0 {
		result.Warning = reason
	} else {
		result.Warning = fmt.Sprintf(`%s；%s`, result.Warning, reason)
	}
	return result
}
