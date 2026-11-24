// store_version_tag.go 应用「安装版本」的解析。
//
// 取数口径按部署类型分流（安装预览与安装任务共用同一份 60 秒进程内缓存）：
//
//  1. Docker 应用只认**镜像标签**（2026-11-21 用户拍板）：应用声明了哪些镜像，
//     就到对应镜像仓库查实际存在的 tag（CNB 制品库走 OpenAPI，其余镜像源走标准
//     Registry v2），项目 Git tag 完全不参与——镜像被清理但仓库 tag 还在的情况
//     不能再出现在安装版本列表里；镜像仓库不可读（如未配置访问令牌 / 私有仓库）
//     时明确报错降级，不拿 Git tag 冒充；
//  2. 二进制应用沿用项目 Git tag（GitHub / Gitee / CNB）；
//  3. 平台不可用 / 列表为空时回退应用注册的版本（app.toml 的 version），安装不中断。
//
// 请求显式携带 version 时仍要求命中平台列表：Docker 应用的版本会被写进镜像地址，
// 不能由任意字符串注入。未携带 version 时取平台最新 tag——版本即镜像 tag 是唯一
// 口径，应用描述必须自己引用 `${STORE_IMAGE_TAG}` / `${STORE_APP_VERSION}`。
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

// storeTagCacheEntry 一次 tag 拉取的缓存条目（result 与 err 恰有一个非空：
// 失败结果同样缓存，避免镜像仓库不可达时每次安装计划都重试完整超时）
type storeTagCacheEntry struct {
	result *StoreRepoTagsResult
	err    error
	at     time.Time
}

// storeTagCache 进程内缓存（key = 仓库键 + 应用标识 + 安装类型）
var storeTagCache sync.Map

// storeVersionTagFetcher 平台版本列表取数入口（单测替换为桩，避免请求真实平台）
var storeVersionTagFetcher = storeAppVersionTagsCached

// storeRegistryTagFetcher / storeGitTagFetcher / storeImageTagFetcher
// 三个数据源的取数入口（单测替换为桩）。
var (
	storeRegistryTagFetcher = storeAppRegistryTags
	storeGitTagFetcher      = FetchStoreRepoTags
	storeImageTagFetcher    = storeAppImageTags
)

// storeAppVersionTagsCached 应用版本列表（命中未过期缓存时不请求远端；
// 成功与失败结果共享同一 TTL）
func storeAppVersionTagsCached(app *storedata.App, spec *StoreAppSpec, typ string) (*StoreRepoTagsResult, error) {
	// 缓存键必须用实际取数类型：请求传 binary 但应用只声明 docker 时，取数会
	// 按 docker 走镜像 tag，若键仍写 binary 就会与清理方（同样归一化）错开
	key := storeAppTagCacheKey(app, storeAppVersionType(app, spec, typ))
	if key == `` {
		return nil, fmt.Errorf(`应用记录为空，无法获取平台版本列表`)
	}
	if entry, ok := storeTagCache.Load(key); ok {
		cached, _ := entry.(storeTagCacheEntry)
		if (cached.result != nil || cached.err != nil) && time.Since(cached.at) < storeTagCacheTTL {
			return cached.result, cached.err
		}
	}
	result, err := storeAppVersionTags(app, spec, typ)
	storeTagCache.Store(key, storeTagCacheEntry{result: result, err: err, at: time.Now()})
	return result, err
}

// clearStoreAppTagCache 失效应用的版本列表缓存（更新成功后立即重查目标版本）。
// 与 storeAppVersionTagsCached 用同一套归一化类型，避免清理错键。
func clearStoreAppTagCache(app *storedata.App, typ string) {
	if app == nil {
		return
	}
	spec, _ := ParseStoreApp([]byte(app.Spec))
	if key := storeAppTagCacheKey(app, storeAppVersionType(app, spec, typ)); key != `` {
		storeTagCache.Delete(key)
	}
}

// storeAppTagCacheKey 缓存键：同一应用（仓库键 + 标识 + 安装类型）唯一
// （双类型应用 docker / binary 的版本来源不同，不能共用同一份缓存）
func storeAppTagCacheKey(app *storedata.App, typ string) string {
	if app == nil {
		return ``
	}
	repoKey := strings.TrimSpace(app.RepoKey)
	ident := strings.TrimSpace(app.Ident)
	if repoKey == `` || ident == `` {
		return ``
	}
	return repoKey + `#` + ident + `#` + strings.TrimSpace(typ)
}

// storeAppVersionType 版本取数依据的安装类型：请求显式指定的类型优先
// （双类型应用安装时用户选的形态决定取数来源），其次应用描述主类型
// （仅当描述解析出实际内容——ident 非空；空描述的缺省 docker 不作数），
// 最后回退安装记录固化的类型；都没有时按 docker（与应用描述规范的缺省一致）。
func storeAppVersionType(app *storedata.App, spec *StoreAppSpec, requested string) string {
	if requested = strings.TrimSpace(requested); requested != `` && spec != nil && spec.HasType(requested) {
		return requested
	}
	if spec != nil && strings.TrimSpace(spec.Ident) != `` {
		if typ := strings.TrimSpace(spec.Type); typ != `` {
			return typ
		}
	}
	if app != nil {
		if typ := strings.TrimSpace(app.Type); typ != `` {
			return typ
		}
	}
	return StoreTypeDocker
}

// storeAppVersionTags 实时取数：Docker 应用以「实际镜像 tag」为唯一来源；
// 二进制应用沿用项目 Git tag。镜像仓库不可读时宁可报错降级，也不拿仓库 tag 冒充镜像。
func storeAppVersionTags(app *storedata.App, spec *StoreAppSpec, typ string) (*StoreRepoTagsResult, error) {
	installType := storeAppVersionType(app, spec, typ)
	if installType == StoreTypeDocker {
		if spec == nil && app != nil {
			spec, _ = ParseStoreApp([]byte(app.Spec))
		}
		if spec == nil {
			return nil, fmt.Errorf(`应用描述为空，无法识别镜像引用`)
		}
		repoSlug := ``
		if target, err := parseStoreRepoTarget(storeAppRepoURL(app)); err == nil {
			repoSlug = target.Slug
		}
		result, err := storeImageTagFetcher(spec, repoSlug)
		if err != nil {
			return nil, fmt.Errorf(`应用版本以镜像标签为准，但实际镜像 tag 不可用：%v`, err)
		}
		return result, nil
	}
	repoURL := storeAppRepoURL(app)
	if repoURL == `` {
		return nil, fmt.Errorf(`应用未提供可识别的项目地址（repository），无法获取平台版本列表`)
	}
	result, err := storeGitTagFetcher(repoURL)
	if err != nil {
		return nil, err
	}
	if result == nil || len(result.Tags) == 0 {
		return nil, fmt.Errorf(`项目暂无可用的版本 tag`)
	}
	return result, nil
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

// storeAppTagsSupported 报告应用能否拉取平台版本列表，并返回来源标识。
// 离线导入的应用不走平台（安装包与本机镜像归档自洽），一律不可拉取。
// Docker 应用看镜像引用能否定位到镜像仓库（与 storeAppImageTags 同口径），
// 二进制应用看项目地址能否识别出平台。typ 可选：双类型应用按实际安装类型
// 判定来源，不传时按应用主类型。
func storeAppTagsSupported(app *storedata.App, typ ...string) (bool, string) {
	if StoreIsOfflineApp(app) {
		return false, ``
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		spec = nil
	}
	requested := ``
	if len(typ) > 0 {
		requested = typ[0]
	}
	if storeAppVersionType(app, spec, requested) == StoreTypeDocker {
		if spec != nil && storeSpecHasListableImage(spec) {
			// 来源标识：CNB 制品库镜像标 cnb，其余镜像源标 registry
			for _, image := range storeSpecRegistryImages(spec) {
				if host, _, ok := storeImageRepo(image); ok {
					if isStoreCNBRegistryHost(host) {
						return true, `cnb`
					}
					return true, `registry`
				}
			}
			return false, ``
		}
		return false, ``
	}
	target, err := parseStoreRepoTarget(storeAppRepoURL(app))
	if err != nil {
		return false, ``
	}
	return true, target.Platform
}

// storeSpecHasListableImage 应用是否声明了能定位到镜像仓库的镜像引用
// （CNB 制品库或带 registry 域名 / Docker Hub 形态的引用均可）。
func storeSpecHasListableImage(spec *StoreAppSpec) bool {
	for _, image := range storeSpecRegistryImages(spec) {
		if _, _, ok := storeImageRepo(image); ok {
			return true
		}
	}
	return false
}

// resolveStoreAppVersion 解析本次安装版本，返回选定的 tag 与需要提示的告警。
//   - 渠道声明滚动标签（开发版）：镜像 tag 固定跟随该标签，安装版本不参与渲染；
//   - 请求带 version：必须命中平台 tag 列表（校验失败报错，避免任意字符串注入镜像）；
//   - 请求不带 version：取平台最新 tag（列表首位）；
//   - 平台不可用 / 列表为空：返回空串，由调用方沿用应用注册版本（只告警不阻断）。
//
// 这里不再判断「应用镜像是否真的引用版本」——版本即镜像 tag 是唯一口径，
// 应用描述必须自己引用 `${STORE_IMAGE_TAG}` / `${STORE_APP_VERSION}`；
// 描述把 tag 写死的历史应用由 store_channel_image_tag.go 在渲染后兜底改写。
func resolveStoreAppVersion(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest) (string, []string, error) {
	if storeChannelHasRollingTag(spec, req.Channel) {
		return ``, nil, nil
	}
	result, err := storeVersionTagFetcher(app, spec, req.Type)
	if tag := strings.TrimSpace(req.Version); tag != `` {
		return resolveExplicitStoreVersion(tag, result, err)
	}
	if err != nil || result == nil || len(result.Tags) == 0 {
		return ``, storeVersionFallbackWarnings(app, spec, err), nil
	}
	return result.Tags[0].Name, nil, nil
}

// resolveExplicitStoreVersion 校验用户选定 / 手填的 tag：
//   - 先按 Docker tag 规则做格式校验，杜绝空串与非法字符进入镜像地址；
//   - 平台列表可用时优先命中列表，未命中仍允许按自定义 tag 尝试安装；
//   - 平台列表不可用（网络 / 令牌）时不阻断，直接采用自定义 tag并返回告警。
func resolveExplicitStoreVersion(tag string, result *StoreRepoTagsResult, fetchErr error) (string, []string, error) {
	tag = strings.TrimSpace(tag)
	if err := validateStoreImageTag(tag); err != nil {
		return ``, nil, fmt.Errorf(`版本 tag %q 不合法: %w`, tag, err)
	}
	if fetchErr != nil || result == nil || len(result.Tags) == 0 {
		reason := `平台版本列表不可用`
		if fetchErr != nil {
			reason = fetchErr.Error()
		}
		return tag, []string{fmt.Sprintf(`获取平台版本列表失败（%s），本次按自定义 tag %s 尝试安装`, reason, tag)}, nil
	}
	for _, item := range result.Tags {
		if item.Name == tag {
			return tag, nil, nil
		}
	}
	return tag, []string{fmt.Sprintf(`自定义 tag %s 不在平台当前版本列表中，将按该 tag 尝试安装`, tag)}, nil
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

// storeInstallVersion 安装记录版本：选定 tag 优先，否则应用描述版本
func storeInstallVersion(appVersion, tagVersion string) string {
	if tagVersion != `` {
		return tagVersion
	}
	return appVersion
}
