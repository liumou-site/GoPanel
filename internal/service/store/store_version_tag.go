// store_version_tag.go 应用「安装版本」的解析。
//
// 取数优先级（安装预览与安装任务共用同一份 60 秒进程内缓存）：
//
//  1. 应用镜像托管在 CNB 制品库时，只认制品库里**实际存在的镜像 tag**——
//     镜像被清理但仓库 Git tag 还在的情况不能再出现在安装版本列表里；
//     制品库不可读（如未配置访问令牌）时明确报错降级，不拿 Git tag 冒充；
//  2. 其它镜像（GitHub / Gitee / Docker Hub 等）沿用项目 Git tag；
//  3. 平台不可用 / 列表为空时回退应用注册的版本（app.toml 的 version），安装不中断。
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

// storeRegistryTagFetcher / storeGitTagFetcher 两个数据源的取数入口（单测替换为桩）。
var (
	storeRegistryTagFetcher = storeAppRegistryTags
	storeGitTagFetcher      = FetchStoreRepoTags
)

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

// storeAppVersionTags 实时取数：CNB 制品库的应用以「实际镜像 tag」为唯一来源；
// 其它应用沿用项目 Git tag。制品库不可读时宁可报错降级，也不拿仓库 tag 冒充镜像。
func storeAppVersionTags(app *storedata.App, spec *StoreAppSpec) (*StoreRepoTagsResult, error) {
	repoURL := storeAppRepoURL(app)
	if storeSpecHasCNBRegistryImage(spec) {
		slug := ``
		if target, err := parseStoreRepoTarget(repoURL); err == nil {
			slug = target.Slug
		}
		registry, err := storeRegistryTagFetcher(spec, slug)
		if err != nil {
			return nil, fmt.Errorf(`应用镜像托管在 CNB 制品库，但实际镜像 tag 不可用：%v`, err)
		}
		if registry == nil || len(registry.Tags) == 0 {
			return nil, fmt.Errorf(`CNB 制品库中该镜像暂无可用 tag`)
		}
		return registry, nil
	}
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

// storeAppTagsSupported 报告应用能否拉取平台版本列表，并返回平台标识。
// 离线导入的应用不走平台（安装包与本机镜像归档自洽），一律不可拉取。
func storeAppTagsSupported(app *storedata.App) (bool, string) {
	if StoreIsOfflineApp(app) {
		return false, ``
	}
	// 镜像托管 CNB 制品库时，版本列表取制品库实际镜像 tag，
	// 不依赖应用是否声明了可识别的项目地址。
	if spec, err := ParseStoreApp([]byte(app.Spec)); err == nil && storeSpecHasCNBRegistryImage(spec) {
		return true, `cnb`
	}
	target, err := parseStoreRepoTarget(storeAppRepoURL(app))
	if err != nil {
		return false, ``
	}
	return true, target.Platform
}

// resolveStoreAppVersion 解析本次安装版本，返回选定的 tag 与需要提示的告警。
//   - 渠道声明滚动标签（开发版）：镜像 tag 固定跟随该标签，安装版本不参与渲染；
//   - 请求带 version：必须命中平台 tag 列表（校验失败报错，避免任意字符串注入镜像）；
//   - 请求不带 version：取平台最新 tag（列表首位）；
//   - 平台不可用 / 列表为空：返回空串，由调用方沿用应用注册版本（只告警不阻断）。
//
// 这里不再判断「应用镜像是否真的引用版本」——版本即镜像 tag 是唯一口径，
// 应用描述必须自己引用 `${STORE_IMAGE_TAG}` / `${STORE_APP_VERSION}`。
func resolveStoreAppVersion(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest) (string, []string, error) {
	if storeChannelHasRollingTag(spec, req.Channel) {
		return ``, nil, nil
	}
	result, err := storeVersionTagFetcher(app, spec)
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
