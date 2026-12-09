// store_channel_image_tag.go 把渠道镜像的 tag 段对齐到本次安装的版本。
//
// 规范要求应用描述让渠道镜像引用 `${STORE_IMAGE_TAG}`（见 docs/store/spec.md），
// 但商店里仍有把版本号直接写死的历史描述（如 `image = "2fauth/2fauth:8.0.2"`）。
// 这类描述下用户在向导里选 / 填了版本也不会改变镜像地址：预览停在描述版本，
// 安装也拉描述版本，「版本即镜像 tag」的承诺落空。
//
// 因此面板做一次兜底改写：目标标签取「渠道滚动标签 > 本次安装版本」，与
// STORE_IMAGE_TAG 的取值口径一致；改写放在 ApplyStoreChannelVars 之后，
// 预览 / 计划 / 安装三条链路因此得到同一个地址。
//
// 只有确实能对齐时才改写，其余形态原样放过（宁可不动，也不猜）：
//   - 版本未知（平台 tag 列表不可用且无滚动标签）—— 没有依据，保持描述原样；
//   - 目标标签非法（含空格 / 斜杠 / 非 Docker tag 字符）—— 无法确定要改成什么；
//   - 地址里还有未解出的 `${...}` 占位 —— 地址本身还不完整，改 tag 只会掩盖缺参；
//   - digest 固定引用（`name@sha256:...`）—— 摘要优先，不往里塞 tag。
package service

import (
	"fmt"
	"strings"
)

// rewriteChannelImageTag 把镜像地址的 tag 段改写为 tag。
//
// 有 tag 段则替换，无 tag 段则追加（隐式 latest 与所选版本不一致）；
// 返回值第二项表示是否真的改写了，供告警与界面提示区分「描述本来就跟随版本」。
func rewriteChannelImageTag(image, tag string) (string, bool) {
	ref := strings.TrimSpace(image)
	tag = strings.TrimSpace(tag)
	if strings.Compare(ref, ``) == 0 || strings.Compare(tag, ``) == 0 {
		return image, false
	}
	if strings.ContainsAny(ref, `@${}`) {
		return image, false
	}
	if err := validateStoreImageTag(tag); err != nil {
		return image, false
	}
	current := storeImageTagOf(ref)
	if strings.Compare(current, tag) == 0 {
		return image, false
	}
	if strings.Compare(current, ``) == 0 {
		return ref + `:` + tag, true
	}
	// current 是地址末尾的 tag 段（不含 /），去掉它再拼新标签；
	// 这样 registry 端口（host:5000/img）不会被误当成 tag 改掉
	return strings.TrimSuffix(ref, `:`+current) + `:` + tag, true
}

// storeChannelImageTarget 本次安装真正生效的镜像标签：
// 渠道滚动标签优先（开发版 dev 等），其次选定的安装版本。
// 两者都没有（平台版本列表不可用、用户也没填）时返回空串 —— 此时没有依据改写。
func storeChannelImageTarget(spec *StoreAppSpec, channel, version string) string {
	if rolling := storeChannelRollingTag(spec, channel); strings.Compare(rolling, ``) != 0 {
		return rolling
	}
	return strings.TrimSpace(version)
}

// applyStoreChannelImageTag 把变量表里的 CHANNEL_IMAGE 对齐到 target。
//
// 必须在 ApplyStoreChannelVars 之后调用（CHANNEL_IMAGE 由它注入）。
// 返回是否发生改写 —— 调用方据此决定要不要提示「该应用描述未引用 ${STORE_IMAGE_TAG}」。
func applyStoreChannelImageTag(vars map[string]string, target string) bool {
	if len(vars) == 0 {
		return false
	}
	image, ok := vars[storeVarChannelImage]
	if !ok {
		return false
	}
	next, rewritten := rewriteChannelImageTag(image, target)
	if !rewritten {
		return false
	}
	vars[storeVarChannelImage] = next
	return true
}

// storeImageTagOverrideWarning 兜底改写后的计划告警：说清「地址为什么和描述不同」，
// 并提醒上游修正描述 —— 否则商店更新前每次安装都要靠面板改写一次。
func storeImageTagOverrideWarning(vars map[string]string) string {
	return fmt.Sprintf(`应用描述把镜像 tag 写死（未引用 ${STORE_IMAGE_TAG}），本次已按安装版本 %s 改写镜像地址为 %s；建议上游更新应用描述后同步商店`,
		vars[storeVarImageTag], vars[storeVarChannelImage])
}
