// store_release_info.go 版本 tag 的「平台发布元信息」取数入口与缓存。
//
// 一键更新弹窗要告诉用户「这次升到哪个 tag、什么时候发布、发布说明是什么、
// 是正式版还是预发布」，而商店应用的版本列表只有 tag 名与提交时间。
// 这里按「平台 + 仓库 + tag」取发布平台的 Release 记录（各平台实现见
// store_release_info_fetch.go）。
//
// 取不到是常态（很多项目只打 tag 不建 Release）：统一返回 Found=false 的元信息，
// 由调用方降级为「只显示 tag 与时间」。缓存按「平台 + 仓库 + tag」10 分钟，
// 网络失败用更短的负缓存，避免列表与弹窗反复打限流接口。
package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeReleaseMeta 一个 tag 的平台发布元信息（Found=false 表示平台没有该 Release）
type storeReleaseMeta struct {
	Tag         string    // tag 原文（如 v0.4.2）
	PublishedAt time.Time // 发布时间（更新时间优先，创建时间兜底；零值表示未知）
	Prerelease  bool      // 平台是否标记为预发布
	Notes       string    // 发布说明正文（可能为空）
	URL         string    // 发布页地址（前端「查看发布页」入口）
	Found       bool      // 是否取到该 tag 的 Release 记录
}

// 发布元信息的缓存节奏与响应上限
const (
	// storeReleaseMetaTTL 取到结果（含「确实没有 Release」）的缓存时长：
	// 发布说明极少变动，10 分钟足够且能挡住列表刷新
	storeReleaseMetaTTL = 10 * time.Minute
	// storeReleaseMetaFailTTL 取数失败（网络 / 限流 / 令牌不足）的负缓存时长
	storeReleaseMetaFailTTL = 2 * time.Minute
	// storeReleaseNotesMaxLen 发布说明展示上限：超长正文截断，
	// 避免把几 MB 的 CHANGELOG 原样塞进列表与弹窗响应
	storeReleaseNotesMaxLen = 20000
)

// storeReleaseMetaCacheEntry 缓存条目（ok=false 表示上次取数失败）
type storeReleaseMetaCacheEntry struct {
	meta *storeReleaseMeta
	ok   bool
	at   time.Time
}

// storeReleaseMetaCache 进程内缓存（key = 平台#仓库#tag）
var storeReleaseMetaCache sync.Map

// storeReleaseMetaFetcher 取数入口（单测替换为桩，避免请求真实平台）
var storeReleaseMetaFetcher = fetchStoreReleaseMetaByTag

// storeAppReleaseMeta 取应用某个 tag 的发布元信息。
// 失败（无仓库地址 / 不支持平台 / 网络错误）返回 error，由调用方降级展示；
// 「平台没有该 Release」不算错误，返回 Found=false 的元信息。
func storeAppReleaseMeta(app *storedata.App, tag string) (*storeReleaseMeta, error) {
	tag = strings.TrimSpace(tag)
	if app == nil || strings.Compare(tag, ``) == 0 {
		return nil, fmt.Errorf(`缺少应用或 tag，无法获取发布信息`)
	}
	target, err := parseStoreRepoTarget(storeAppRepoURL(app))
	if err != nil {
		return nil, err
	}
	key := target.Platform + `#` + target.Slug + `#` + tag
	if cached, hit := storeReleaseMetaCached(key); hit {
		if !cached.ok || cached.meta == nil {
			return nil, fmt.Errorf(`发布信息暂不可用（近期请求失败，稍后重试）`)
		}
		return cached.meta, nil
	}
	meta, err := storeReleaseMetaFetcher(target, tag)
	storeReleaseMetaCache.Store(key, storeReleaseMetaCacheEntry{meta: meta, ok: err == nil, at: time.Now()})
	if err != nil {
		return nil, err
	}
	return meta, nil
}

// storeReleaseMetaCached 读取有效缓存（过期即删）
func storeReleaseMetaCached(key string) (storeReleaseMetaCacheEntry, bool) {
	raw, ok := storeReleaseMetaCache.Load(key)
	if !ok {
		return storeReleaseMetaCacheEntry{}, false
	}
	entry, _ := raw.(storeReleaseMetaCacheEntry)
	ttl := storeReleaseMetaTTL
	if !entry.ok {
		ttl = storeReleaseMetaFailTTL
	}
	if time.Since(entry.at) >= ttl {
		storeReleaseMetaCache.Delete(key)
		return storeReleaseMetaCacheEntry{}, false
	}
	return entry, true
}

// truncateStoreReleaseNotes 发布说明截断到展示上限（按字节安全截断到字符边界）
func truncateStoreReleaseNotes(notes string) string {
	notes = strings.TrimSpace(notes)
	if len(notes) <= storeReleaseNotesMaxLen {
		return notes
	}
	cut := storeReleaseNotesMaxLen
	for cut > 0 && !utf8StartByte(notes[cut]) {
		cut--
	}
	return strings.TrimSpace(notes[:cut]) + "\n…（发布说明过长，已截断）"
}

// utf8StartByte 判断字节是否为 UTF-8 字符起始字节（续字节形如 10xxxxxx）
func utf8StartByte(b byte) bool { return b&0xC0 != 0x80 }
