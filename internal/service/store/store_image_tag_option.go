// store_image_tag_option.go 把「独立的镜像标签参数」并入安装版本。
//
// 有些历史应用描述把镜像 tag 写成动态参数（如
// image = "docker.cnb.cool/owner/app:${DNSGO_TAG}"，[[options]] 里声明
// DDNS_GO_TAG / DNSGO_TAG 标签为「镜像标签」）。界面因此同时出现
// 「安装版本」和「镜像标签」两个下拉，且两者各管各的：用户选了 v1.9.1，
// 镜像却仍是 :latest。
//
// 统一口径：安装版本 == 镜像标签。后端从描述模板里识别出这类参数，
// 用本次安装选定的版本（或渠道滚动标签）覆盖它，并告诉前端把这些参数
// 从动态表单里隐藏——界面只剩一个「安装版本」下拉。
package service

import (
	"strings"
)

// storeImageTagOptionKeys 找出「决定镜像 tag」的动态参数键。
// 判定：渠道镜像 / 编排 image 的 tag 段是单个 ${KEY} 占位，且 KEY 是声明过的 option。
func storeImageTagOptionKeys(spec *StoreAppSpec) []string {
	if spec == nil {
		return nil
	}
	declared := make(map[string]bool, len(spec.Options))
	for _, opt := range spec.Options {
		if key := strings.TrimSpace(opt.Key); strings.Compare(key, ``) != 0 {
			declared[key] = true
		}
	}
	templates := make([]string, 0, len(spec.Channels)+2)
	for _, ch := range spec.Channels {
		templates = append(templates, ch.Image)
	}
	templates = append(templates, storeComposeImageRefs(spec.Compose)...)
	seen := map[string]bool{}
	out := make([]string, 0, 2)
	for _, template := range templates {
		key, ok := storeImageTagVarName(template)
		if !ok || !declared[key] || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return out
}

// storeImageTagVarName 取镜像地址 tag 段的 ${VAR} 变量名（非占位 tag 返回 false）。
func storeImageTagVarName(image string) (string, bool) {
	ref := strings.Trim(strings.TrimSpace(image), `"'`)
	slash := strings.LastIndex(ref, `/`)
	colon := strings.LastIndex(ref, `:`)
	if colon <= slash || colon == len(ref)-1 {
		return ``, false // 冒号属于 registry 端口，或地址没有 tag
	}
	tag := strings.TrimSpace(ref[colon+1:])
	if !strings.HasPrefix(tag, `${`) || !strings.HasSuffix(tag, `}`) {
		return ``, false
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(tag, `${`), `}`))
	if strings.Compare(name, ``) == 0 || strings.ContainsAny(name, `${}`) {
		return ``, false
	}
	return name, true
}

// applyStoreImageTagVars 用本次安装的镜像 tag 覆盖所有独立的标签参数。
// 必须在 ApplyStoreChannelVars 之前调用：渠道镜像会在那里一次性渲染完成。
func applyStoreImageTagVars(spec *StoreAppSpec, vars map[string]string, channel, version string) {
	if vars == nil {
		return
	}
	keys := storeImageTagOptionKeys(spec)
	if len(keys) == 0 {
		return
	}
	tag := storeChannelRollingTag(spec, channel) // 开发版等滚动标签优先
	if strings.Compare(tag, ``) == 0 {
		tag = strings.TrimSpace(version)
	}
	if strings.Compare(tag, ``) == 0 {
		tag = vars[builtinStoreVarPrefix+`APP_VERSION`] // 回退应用注册版本
	}
	if strings.Compare(tag, ``) == 0 {
		return
	}
	for _, key := range keys {
		vars[key] = tag
	}
}
