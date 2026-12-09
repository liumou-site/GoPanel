// store_version_image.go 从渲染完成的镜像地址反推版本号，以及依赖版本的
// 镜像兼容性检测（PostgreSQL 18+ 数据目录布局）。
//
// 用途：商店描述的 version 与实际安装镜像脱节时（用户自定义镜像版本、
// 渠道镜像更新），已安装列表展示实际版本而不是描述版本。
package service

import (
	"strconv"
	"strings"
)

// storeImageTagOf 取镜像地址的 tag 段原始值（不做版本形过滤）；
// 无 tag 或命中的是 registry 端口（host:5000/img）时返回空串。
func storeImageTagOf(image string) string {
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
	return tag
}

// storeImageVersionTag 从渲染完成的镜像地址提取版本形 tag 作为安装记录版本
// （如 postgres:18 → 18、mysql:8.4-alpine → 8.4）。非版本形 tag
// （latest / bookworm 等）返回空串。
func storeImageVersionTag(image string) string {
	tag := storeImageTagOf(image)
	if strings.Compare(tag, ``) == 0 {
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
	if strings.Compare(tag, ``) == 0 {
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
