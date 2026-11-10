// store_version_tag.go 应用「安装版本」的解析。
//
// 取数优先级（安装预览与安装任务共用同一份 60 秒进程内缓存）：
//
//  1. 平台版本列表 —— 项目 Git tag（GitHub / Gitee / CNB，CNB 走官方 SDK），
//     仓库没有 tag 时回落 CNB 制品库的镜像 tag；
//  2. 平台不可用 / 列表为空时回退应用注册的版本（app.toml 的 version，落库后
//     即商店应用记录的 version），安装不中断。
//
// 请求显式携带 version 时仍要求命中平台列表：版本会被写进镜像地址，不能由
// 任意字符串注入。只有「应用声明的镜像 / 下载地址确实引用版本」时，平台
// 最新 tag 才会覆盖安装版本（否则镜像不随版本变化，覆盖只会让安装记录失真）。
package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeTagCacheTTL 版本列表进程内缓存时长：安装预览与安装任务两次解析
// 共用一次远端请求（缓存过期后由下次解析重新拉取）
const storeTagCacheTTL = 60 * time.Second

// storeTagCacheEntry 一次 tag 拉取的缓存条目
type storeTagCacheEntry struct {
	result *StoreRepoTagsResult
	at     time.Time
}

// storeTagCache 进程内缓存（key = 仓库键 + 应用标识）
var storeTagCache sync.Map

// storeVersionTagFetcher 平台版本列表取数入口（单测替换为桩，避免请求真实平台）
var storeVersionTagFetcher = storeAppVersionTagsCached

// storeAppVersionTagsCached 应用版本列表（命中未过期缓存时不请求远端）
func storeAppVersionTagsCached(app *storedata.App, spec *StoreAppSpec) (*StoreRepoTagsResult, error) {
	key := storeAppTagCacheKey(app)
	if key == `` {
		return nil, fmt.Errorf(`应用记录为空，无法获取平台版本列表`)
	}
	if entry, ok := storeTagCache.Load(key); ok {
		cached, _ := entry.(storeTagCacheEntry)
		if cached.result != nil && time.Since(cached.at) < storeTagCacheTTL {
			return cached.result, nil
		}
	}
	result, err := storeAppVersionTags(app, spec)
	if err != nil {
		return nil, err
	}
	storeTagCache.Store(key, storeTagCacheEntry{result: result, at: time.Now()})
	return result, nil
}

// storeAppTagCacheKey 缓存键：同一应用（仓库键 + 标识）唯一
func storeAppTagCacheKey(app *storedata.App) string {
	if app == nil {
		return ``
	}
	repoKey := strings.TrimSpace(app.RepoKey)
	ident := strings.TrimSpace(app.Ident)
	if repoKey == `` || ident == `` {
		return ``
	}
	return repoKey + `#` + ident
}

// storeAppVersionTags 实时取数：Git tag 优先，为空时回落制品库镜像 tag。
func storeAppVersionTags(app *storedata.App, spec *StoreAppSpec) (*StoreRepoTagsResult, error) {
	repoURL := storeAppRepoURL(app)
	var gitErr error
	var gitResult *StoreRepoTagsResult
	if repoURL != `` {
		result, err := FetchStoreRepoTags(repoURL)
		switch {
		case err != nil:
			gitErr = err
		case len(result.Tags) > 0:
			return result, nil
		default:
			gitResult = result // 仓库确实没有 tag：制品库回落失败时原样返回空列表
		}
	}
	slug := ``
	if target, err := parseStoreRepoTarget(repoURL); err == nil {
		slug = target.Slug
	}
	if registry, err := storeAppRegistryTags(spec, slug); err == nil {
		return registry, nil
	}
	switch {
	case gitResult != nil:
		return gitResult, nil
	case gitErr != nil:
		return nil, gitErr
	case repoURL == ``:
		return nil, fmt.Errorf(`应用未提供可识别的项目地址（repository），无法获取平台版本列表`)
	default:
		return nil, fmt.Errorf(`项目暂无可用的版本 tag`)
	}
}

// storeAppRepoURL 应用的项目地址：repository 优先，其次描述文件所在仓库主页
// （自注册方式的 GoPanel.toml 绝对地址换算），最后是 homepage。
// 只返回能识别出平台的地址（GitHub / Gitee / CNB），都不匹配时返回空串。
func storeAppRepoURL(app *storedata.App) string {
	if app == nil {
		return ``
	}
	candidates := []string{app.Repository}
	if isStoreRemoteURL(app.LastAppURL) {
		candidates = append(candidates, storeRepoHomeFromURL(app.LastAppURL))
	}
	candidates = append(candidates, app.Homepage)
	for _, candidate := range candidates {
		if _, err := parseStoreRepoTarget(candidate); err == nil {
			return strings.TrimSpace(candidate)
		}
	}
	return ``
}

// storeAppTagsSupported 报告应用能否拉取平台版本列表，并返回平台标识。
// 离线导入的应用不走平台（安装包与本机镜像归档自洽），一律不可拉取。
func storeAppTagsSupported(app *storedata.App) (bool, string) {
	if StoreIsOfflineApp(app) {
		return false, ``
	}
	target, err := parseStoreRepoTarget(storeAppRepoURL(app))
	if err != nil {
		return false, ``
	}
	return true, target.Platform
}

// resolveStoreAppVersion 解析本次安装版本，返回选定的 tag 与需要提示的告警。
//   - 请求带 version：必须命中平台 tag 列表（校验失败报错，避免任意字符串注入镜像）；
//   - 请求不带 version：取平台最新 tag（列表首位），平台不可用 / 应用镜像不随
//     版本变化时返回空串，由调用方沿用应用注册版本。
func resolveStoreAppVersion(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest) (string, []string, error) {
	// 渠道声明了滚动标签（如开发版 dev）：镜像 tag 固定跟随该标签，
	// 安装版本不参与镜像渲染，忽略请求携带的 tag（不再校验平台版本列表）
	if storeChannelHasRollingTag(spec, req.Channel) {
		return ``, nil, nil
	}
	tag := strings.TrimSpace(req.Version)
	result, err := storeVersionTagFetcher(app, spec)
	if tag != `` {
		selected, warnings, resolveErr := resolveExplicitStoreVersion(tag, result, err)
		if resolveErr == nil && !storeAppConsumesVersion(spec) {
			warnings = append(warnings, fmt.Sprintf(
				`应用声明的镜像 / 下载地址未引用版本占位符（${STORE_APP_VERSION}），选定版本 %s 不会改变实际拉取的镜像标签`, tag))
		}
		return selected, warnings, resolveErr
	}
	if err != nil || result == nil || len(result.Tags) == 0 {
		return ``, storeVersionFallbackWarnings(app, spec, err), nil
	}
	if !storeAppConsumesVersion(spec) {
		return ``, nil, nil
	}
	return result.Tags[0].Name, nil, nil
}

// resolveExplicitStoreVersion 校验用户选定的 tag 确实存在于平台列表
func resolveExplicitStoreVersion(tag string, result *StoreRepoTagsResult, fetchErr error) (string, []string, error) {
	if fetchErr != nil || result == nil || len(result.Tags) == 0 {
		reason := `平台版本列表不可用`
		if fetchErr != nil {
			reason = fetchErr.Error()
		}
		return ``, nil, fmt.Errorf(`校验版本 tag 失败: %s`, reason)
	}
	for _, item := range result.Tags {
		if item.Name == tag {
			return tag, nil, nil
		}
	}
	return ``, nil, fmt.Errorf(`版本 tag %s 不在项目 tag 列表中，请刷新版本列表后重新选择`, tag)
}

// storeVersionFallbackWarnings 平台不可用时给出「按注册版本安装」的提示
func storeVersionFallbackWarnings(app *storedata.App, spec *StoreAppSpec, err error) []string {
	if spec == nil || storeAppRepoURL(app) == `` {
		return nil // 应用本身没有项目地址：按注册版本安装是常态，不打扰用户
	}
	version := strings.TrimSpace(spec.Version)
	if version == `` {
		version = `商店未声明版本`
	}
	reason := `平台暂无可用的版本 tag`
	if err != nil {
		reason = err.Error()
	}
	return []string{fmt.Sprintf(`获取平台版本列表失败（%s），本次按应用注册版本 %s 安装`, reason, version)}
}

// storeAppConsumesVersion 应用的镜像 / 下载地址是否真的随版本变化：
// 引用 ${STORE_APP_VERSION}、${VERSION} 占位符，或二进制下载地址里硬编码了
// 描述版本（storeBinaryResolveVersion 会按选定 tag 改写该段）。
func storeAppConsumesVersion(spec *StoreAppSpec) bool {
	if spec == nil {
		return false
	}
	texts := make([]string, 0, len(spec.Channels)+3)
	texts = append(texts, spec.Compose)
	for _, channel := range spec.Channels {
		texts = append(texts, channel.Image)
	}
	for _, text := range texts {
		if storeTextHasVersionPlaceholder(text) {
			return true
		}
	}
	if spec.Binary == nil {
		return false
	}
	texts = texts[:0]
	texts = append(texts, spec.Binary.URL, spec.Binary.BinaryPath)
	for _, text := range texts {
		if storeTextHasVersionPlaceholder(text) {
			return true
		}
		if spec.Version != `` && strings.Contains(text, spec.Version) {
			return true
		}
	}
	return false
}

// storeTextHasVersionPlaceholder 文本是否引用版本占位符
// （STORE_IMAGE_TAG 同样随安装版本变化：稳定版取版本 tag，开发版取滚动标签）
func storeTextHasVersionPlaceholder(text string) bool {
	return strings.Contains(text, `${STORE_APP_VERSION}`) ||
		strings.Contains(text, `${VERSION}`) ||
		strings.Contains(text, `${STORE_IMAGE_TAG}`)
}

// storeInstallVersion 安装记录版本：选定 tag 优先，否则应用描述版本
func storeInstallVersion(appVersion, tagVersion string) string {
	if tagVersion != `` {
		return tagVersion
	}
	return appVersion
}
