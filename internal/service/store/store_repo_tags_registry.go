// store_repo_tags_registry.go 容器应用的 CNB 制品库镜像 tag 取数（与源码 Git tag 无关）。
//
// 容器应用的版本只认镜像仓库实际存在的 tag；镜像托管在 CNB 制品库时走这里，
// 其它 Registry v2 仓库见 store_repo_tags_image.go。取数口径：
//
//  1. 先从应用声明里收集镜像引用（渠道镜像优先，其次编排文件的 image 行），
//     渲染模板变量后剥掉 tag / digest 得到 `<registry>/<路径>`；
//  2. 仅 registry 属于 CNB 制品库域名时适用（其他仓库没有对应接口，且无令牌）；
//  3. 路径按「仓库 slug + 制品名」拆分（同名制品取仓库名，非同名制品取剩余段），
//     再走 SDK 的制品库接口取 tag。
//
// 整条链路失败一律返回错误由调用方降级（安装继续使用应用注册版本），不阻断安装。
package service

import (
	"fmt"
	"strings"
)

// storeRegistryPackage 制品库中的一个镜像制品（仓库标识 + 制品名）
type storeRegistryPackage struct {
	Slug string // 仓库标识（owner/repo）
	Name string // 制品名（仓库内镜像名）
}

// storeSpecHasCNBRegistryImage 应用镜像是否托管在 CNB 制品库。
// 只要有一条渠道镜像 / 编排镜像落在 CNB 制品库，安装版本就必须以制品库
// 实际存在的镜像 tag 为准，不能再拿项目 Git tag 顶替（镜像可能已被清理）。
func storeSpecHasCNBRegistryImage(spec *StoreAppSpec) bool {
	if spec == nil {
		return false
	}
	for _, image := range storeSpecRegistryImages(spec) {
		host, _, ok := storeImageRepo(image)
		if ok && isStoreCNBRegistryHost(host) {
			return true
		}
	}
	return false
}

// storeAppRegistryTags 从应用镜像拉取 CNB 制品库 tag 列表。
func storeAppRegistryTags(spec *StoreAppSpec, repoSlug string) (*StoreRepoTagsResult, error) {
	if spec == nil {
		return nil, fmt.Errorf(`应用描述为空`)
	}
	seen := map[string]bool{}
	lastErr := fmt.Errorf(`应用镜像不在 CNB 制品库`)
	for _, image := range storeSpecRegistryImages(spec) {
		host, path, ok := storeImageRepo(image)
		if !ok || !isStoreCNBRegistryHost(host) {
			continue
		}
		pkg, ok := storeRegistryPackageOf(path, repoSlug)
		if !ok || seen[pkg.Slug+`/`+pkg.Name] {
			continue
		}
		seen[pkg.Slug+`/`+pkg.Name] = true
		tags, err := fetchStoreCNBRegistryTags(pkg)
		if err != nil {
			lastErr = err // 保留真实原因（如未配置令牌），便于界面给出可操作的提示
			continue
		}
		if len(tags) == 0 {
			lastErr = fmt.Errorf(`制品库 %s/%s 暂无可用镜像 tag`, pkg.Slug, pkg.Name)
			continue
		}
		return newStoreRepoTagsResult(storeCNBWebHost+`/`+pkg.Slug, `cnb`, storeTagSourceRegistry, tags), nil
	}
	return nil, fmt.Errorf(`制品库实际镜像 tag 不可用：%w`, lastErr)
}

// storeSpecRegistryImages 收集应用可能使用的镜像引用：
// 渠道镜像按安装参数默认值渲染（模板里的 ${STORE_APP_VERSION} 之类先行展开），
// 其次取编排文件中的 image 行（含手工写死的镜像）。
func storeSpecRegistryImages(spec *StoreAppSpec) []string {
	vars, _ := BuildStoreVars(spec, nil, nil)
	// 注入 CHANNEL_IMAGE：编排里的 `image: ${CHANNEL_IMAGE}` 是常见写法，
	// 不注入会渲染成空串，漏掉真正的制品库镜像
	ApplyStoreChannelVars(spec, ``, vars)
	out := make([]string, 0, len(spec.Channels)+2)
	seen := map[string]bool{}
	appendImage := func(image string) {
		image = strings.TrimSpace(image)
		if strings.Compare(image, ``) == 0 || seen[image] {
			return
		}
		seen[image] = true
		out = append(out, image)
	}
	for _, channel := range spec.Channels {
		appendImage(renderStoreChannelImage(channel.Image, vars))
	}
	for _, image := range storeComposeImageRefs(spec.Compose) {
		appendImage(RenderStoreTemplate(image, vars))
	}
	return out
}

// storeComposeImageRefs 提取编排文件里所有 image 行的取值（去引号，未渲染）
func storeComposeImageRefs(compose string) []string {
	out := make([]string, 0, 2)
	for _, line := range strings.Split(compose, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, `image:`) {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(trimmed, `image:`))
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if strings.Compare(value, ``) != 0 {
			out = append(out, value)
		}
	}
	return out
}

// storeImageRepo 剥掉镜像引用的 tag 与 digest，返回 registry 与仓库路径。
// 无 registry 前缀（如 mysql / user/mysql）按 Docker Hub 处理：
// 单段引用补官方 library 命名空间，返回 host = docker.io。
func storeImageRepo(image string) (host, path string, ok bool) {
	ref := strings.Trim(strings.TrimSpace(image), `"'`)
	if strings.Compare(ref, ``) == 0 || strings.ContainsAny(ref, `${}`) {
		return ``, ``, false
	}
	if idx := strings.Index(ref, `@`); idx >= 0 { // 去掉 digest
		ref = ref[:idx]
	}
	// 末尾 tag 只出现在最后一段路径里（registry 端口形如 host:5000 不算 tag）
	if idx := strings.LastIndex(ref, `/`); idx >= 0 {
		if colon := strings.Index(ref[idx:], `:`); colon >= 0 {
			ref = ref[:idx+colon]
		}
	} else {
		if colon := strings.Index(ref, `:`); colon >= 0 {
			ref = ref[:colon]
		}
		return `docker.io`, `library/` + ref, true // 单段引用（mysql:8.4）= Docker Hub 官方镜像
	}
	slash := strings.Index(ref, `/`)
	if slash <= 0 || slash == len(ref)-1 {
		return ``, ``, false
	}
	host = ref[:slash]
	path = ref[slash+1:]
	if !strings.Contains(host, `.`) && !strings.Contains(host, `:`) {
		return `docker.io`, host + `/` + path, true // 首段不是域名，视为 Docker Hub 命名空间
	}
	// 显式写 docker.io/nginx 时 path 缺官方命名空间：与拉取侧 mirrorImageRef
	// 同口径补 library/，否则 /v2/nginx/tags/list 两侧都会 404
	if storeIsDockerHubHost(host) && !strings.Contains(path, `/`) {
		path = `library/` + path
	}
	return host, path, true
}

// isStoreCNBRegistryHost 是否为 CNB 制品库域名（docker.cnb.cool 及其子域）
func isStoreCNBRegistryHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return strings.EqualFold(host, `docker.cnb.cool`) || strings.HasSuffix(host, `.docker.cnb.cool`)
}

// storeRegistryPackageOf 把制品库镜像路径拆成「仓库 slug + 制品名」。
//
// 制品名 = 镜像路径去掉命名空间（与拉取地址 docker.cnb.cool/<命名空间>/<制品名>
// 对应，含仓库本身：仓库 liumou_site/GoFix 的制品名形如 GoFix/gofix、
// liumou_site/docker 的制品名形如 docker/mysql，大小写不敏感）：
//   - 仓库 slug 可解析且命名空间（slug 去掉末段）与镜像路径前缀对齐时，
//     slug 整体取仓库值，制品名取命名空间之后的全部路径段；
//   - 无法对齐（应用没声明仓库或镜像不在该仓库下）时按镜像路径首段为
//     命名空间拆分：slug = 前两段，制品名 = 首段之后的剩余段。
func storeRegistryPackageOf(imagePath, repoSlug string) (storeRegistryPackage, bool) {
	segments := nonEmptySegments(strings.Split(strings.Trim(imagePath, `/`), `/`))
	if len(segments) < 2 {
		return storeRegistryPackage{}, false
	}
	slugSegs := nonEmptySegments(strings.Split(strings.Trim(repoSlug, `/`), `/`))
	if ns := len(slugSegs) - 1; ns >= 1 && len(segments) > ns &&
		strings.EqualFold(strings.Join(segments[:ns], `/`), strings.Join(slugSegs[:ns], `/`)) {
		return storeRegistryPackage{
			Slug: strings.Join(slugSegs, `/`),
			Name: strings.Join(segments[ns:], `/`),
		}, true
	}
	return storeRegistryPackage{
		Slug: strings.Join(segments[:2], `/`),
		Name: strings.Join(segments[1:], `/`),
	}, true
}
