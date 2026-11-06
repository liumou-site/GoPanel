// store_version_tag.go 开源应用的「按 tag 安装」版本解析：
// 安装请求携带 version（项目 tag 名）时，面板校验该 tag 确实存在于
// 项目实际 tag 列表，并把安装版本覆盖为该 tag —— 商店描述里的 version
// 未及时同步时，用户仍可安装上游最新发布的版本（如 dns-go 在 CNB 发布
// 1.9.0 后无需等商店更新即可安装）。
package service

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// storeTagCacheTTL tag 列表进程内缓存时长：安装预览与安装任务两次解析
// 共用一次远端请求（缓存过期后由下次解析重新拉取）
const storeTagCacheTTL = 60 * time.Second

// storeTagCacheEntry 一次 tag 拉取的缓存条目
type storeTagCacheEntry struct {
	result *StoreRepoTagsResult
	at     time.Time
}

// storeTagCache 进程内缓存（key = 项目地址）
var storeTagCache sync.Map

// storeRepoTagsCached 拉取项目 tag 列表（命中未过期缓存时不请求远端）
func storeRepoTagsCached(repoURL string) (*StoreRepoTagsResult, error) {
	key := strings.TrimSpace(repoURL)
	if entry, ok := storeTagCache.Load(key); ok {
		cached, _ := entry.(storeTagCacheEntry)
		if cached.result != nil && time.Since(cached.at) < storeTagCacheTTL {
			return cached.result, nil
		}
	}
	result, err := FetchStoreRepoTags(key)
	if err != nil {
		return nil, err
	}
	storeTagCache.Store(key, storeTagCacheEntry{result: result, at: time.Now()})
	return result, nil
}

// resolveStoreAppVersion 解析安装请求指定的版本 tag（req.Version）：
//   - 空值返回空串，安装版本沿用应用描述的 version（行为向后兼容）；
//   - 仅开源应用支持（open_source = true 且 repository 可解析）；
//   - tag 必须命中项目实际 tag 列表，避免把任意字符串注入镜像版本。
//
// 返回值为校验通过的 tag 名（用于覆盖 STORE_APP_VERSION 与安装记录版本）。
func resolveStoreAppVersion(spec *StoreAppSpec, req *StoreApplyRequest) (string, error) {
	tag := strings.TrimSpace(req.Version)
	if tag == `` {
		return ``, nil
	}
	if !spec.OpenSource || strings.TrimSpace(spec.Repository) == `` {
		return ``, fmt.Errorf(`该应用未声明开源项目地址（open_source + repository），不支持按 tag 选择安装版本`)
	}
	result, err := storeRepoTagsCached(spec.Repository)
	if err != nil {
		return ``, fmt.Errorf(`校验版本 tag 失败: %w`, err)
	}
	for _, item := range result.Tags {
		if item.Name == tag {
			return tag, nil
		}
	}
	return ``, fmt.Errorf(`版本 tag %s 不在项目 tag 列表中，请刷新版本列表后重新选择`, tag)
}

// storeInstallVersion 安装记录版本：选定 tag 优先，否则应用描述版本
func storeInstallVersion(appVersion, tagVersion string) string {
	if tagVersion != `` {
		return tagVersion
	}
	return appVersion
}

// storeImageVersionTag 从渲染完成的镜像地址提取版本形 tag 作为安装记录版本
// （如 postgres:18 → 18、mysql:8.4-alpine → 8.4）——商店描述 version 与实际
// 安装镜像脱节时（用户自定义镜像版本、渠道镜像更新），已安装列表展示实际版本。
// 非版本形 tag（latest / bookworm 等）返回空串。
func storeImageVersionTag(image string) string {
	image = strings.TrimSpace(image)
	if idx := strings.Index(image, `@`); idx >= 0 { // 去掉 digest
		image = image[:idx]
	}
	idx := strings.LastIndex(image, `:`)
	if idx < 0 {
		return ``
	}
	tag := image[idx+1:]
	if strings.Contains(tag, `/`) { // 命中的是 registry 端口（host:5000/img）
		return ``
	}
	// 剥离变体后缀（18-bookworm / 8.4-alpine → 18 / 8.4）
	if i := strings.IndexAny(tag, `-+`); i > 0 {
		tag = tag[:i]
	}
	if !isStoreVersionTag(tag) {
		return ``
	}
	return tag
}

// storeImageMajorVersion 镜像版本 tag 的主版本号（无法解析返回 0）
func storeImageMajorVersion(image string) int {
	tag := storeImageVersionTag(image)
	if tag == `` {
		return 0
	}
	major, _, _ := strings.Cut(tag, `.`)
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n
}

// storePostgresDataDirWarning PostgreSQL 18+ 镜像数据目录布局变更检测：
// 18+ 镜像要求数据目录挂载到 /var/lib/postgresql（数据改存版本化子目录，
// 兼容 pg_upgrade --link），仍挂 /var/lib/postgresql/data 时容器直接拒绝启动。
func storePostgresDataDirWarning(spec *StoreAppSpec, vars map[string]string) string {
	image := vars[storeVarChannelImage]
	if !strings.Contains(strings.ToLower(image), `postgres`) {
		return ``
	}
	if storeImageMajorVersion(image) < 18 {
		return ``
	}
	if !strings.Contains(spec.Compose, `/var/lib/postgresql/data`) {
		return ``
	}
	return `检测到 PostgreSQL 18+ 镜像但数据目录仍挂载在 /var/lib/postgresql/data：` +
		`18+ 镜像要求数据目录挂载到 /var/lib/postgresql（数据改存版本化子目录），` +
		`保持旧挂载将拒绝启动。请在安装向导「编排文件」中把挂载改为 ` +
		`./data:/var/lib/postgresql，或改用 17 及以下版本；` +
		`旧版本数据请按官方 pg_upgrade 流程迁移后使用`
}
