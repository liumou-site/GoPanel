// store_app_version_source.go 应用「安装版本」的取数来源判定与实际拉取。
//
// 取数口径按部署类型分流：
//  1. Docker 应用只认**镜像标签**（2026-11-21 用户拍板）：应用声明了哪些镜像，
//     就到对应镜像仓库查实际存在的 tag（CNB 制品库走 OpenAPI，其余镜像源走标准
//     Registry v2），项目 Git tag 完全不参与——镜像被清理但仓库 tag 还在的情况
//     不能再出现在安装版本列表里；镜像仓库不可读（如未配置访问令牌 / 私有仓库）
//     时明确报错降级，不拿 Git tag 冒充；
//  2. 二进制应用沿用项目 Git tag（GitHub / Gitee / CNB）；
//  3. 平台不可用 / 列表为空时回退应用注册的版本（app.toml 的 version），安装不中断。
package service

import (
	"fmt"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeAppVersionType 版本取数依据的安装类型：请求显式指定的类型优先
// （双类型应用安装时用户选的形态决定取数来源），其次应用描述主类型
// （仅当描述解析出实际内容——ident 非空；空描述的缺省 docker 不作数），
// 最后回退安装记录固化的类型；都没有时按 docker（与应用描述规范的缺省一致）。
func storeAppVersionType(app *storedata.App, spec *StoreAppSpec, requested string) string {
	if requested = strings.TrimSpace(requested); strings.Compare(requested, ``) != 0 && spec != nil && spec.HasType(requested) {
		return requested
	}
	if spec != nil && strings.Compare(strings.TrimSpace(spec.Ident), ``) != 0 {
		if typ := strings.TrimSpace(spec.Type); strings.Compare(typ, ``) != 0 {
			return typ
		}
	}
	if app != nil {
		if typ := strings.TrimSpace(app.Type); strings.Compare(typ, ``) != 0 {
			return typ
		}
	}
	return StoreTypeDocker
}

// storeAppVersionTags 实时取数：Docker 应用以「实际镜像 tag」为唯一来源；
// 二进制应用沿用项目 Git tag。镜像仓库不可读时宁可报错降级，也不拿仓库 tag 冒充镜像。
func storeAppVersionTags(app *storedata.App, spec *StoreAppSpec, typ string) (*StoreRepoTagsResult, error) {
	installType := storeAppVersionType(app, spec, typ)
	if strings.Compare(installType, StoreTypeDocker) == 0 {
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
	if strings.Compare(repoURL, ``) == 0 {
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
	if strings.Compare(storeAppVersionType(app, spec, requested), StoreTypeDocker) == 0 {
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
