// store_channel_dev.go 开发版渠道的声明与规范化。
//
// 应用规范用两个顶层字段表达「是否发布开发版」与开发版滚动标签：
//
//	dev     = true    # 发布开发版：安装向导的「版本类型」出现开发版
//	dev_tag = "dev"   # 开发版默认滚动标签（dev = true 时必填）
//
// 开发版渠道的镜像 tag 固定跟随滚动标签（如 dev），不随「安装版本」下拉变化；
// 稳定版 / 测试版没有滚动标签，镜像 tag 跟随用户选定的版本 tag。
// 因此渠道镜像统一写成 `${IMAGE}:${STORE_IMAGE_TAG}` 就够，应用无需再声明
// 一个独立的「镜像标签」参数。
package service

import (
	"fmt"
	"strings"
)

// storeChannelOptions 渠道规范化的开发版开关（由 app.toml 顶层字段解析而来）
type storeChannelOptions struct {
	enabled bool   // 是否发布开发版（dev = true）
	tag     string // 开发版默认滚动标签（dev_tag）
}

// resolveStoreDevChannel 解析开发版声明：dev 与 dev_tag 必须成对声明 ——
// dev = true 表示发布开发版，dev_tag 是开发版默认滚动标签；只写其中一个
// 一律报错，避免出现「有开关没标签」或「有标签没开关」的半套配置。
func resolveStoreDevChannel(enabled bool, tag string) (storeChannelOptions, error) {
	tag = strings.TrimSpace(tag)
	if !enabled {
		if strings.Compare(tag, ``) != 0 {
			return storeChannelOptions{}, fmt.Errorf(
				`声明了 dev_tag 但未开启开发版：请补充 dev = true，或改用 [[channels]] 的 tag 为单个渠道指定滚动标签`)
		}
		return storeChannelOptions{}, nil
	}
	if strings.Compare(tag, ``) == 0 {
		return storeChannelOptions{}, fmt.Errorf(
			`开启开发版（dev = true）时必须声明 dev_tag 滚动标签，如 dev_tag = "dev"`)
	}
	if err := validateStoreImageTag(tag); err != nil {
		return storeChannelOptions{}, err
	}
	return storeChannelOptions{enabled: true, tag: tag}, nil
}

// validateStoreImageTag 校验滚动标签可作为镜像 tag：Docker 只允许字母、数字、
// 下划线、点与中划线，首字符不能是点或中划线，长度上限 128。
func validateStoreImageTag(tag string) error {
	if strings.Compare(tag, ``) == 0 {
		return fmt.Errorf(`镜像标签不能为空`)
	}
	if len(tag) > 128 {
		return fmt.Errorf(`滚动标签 %s 过长（最多 128 个字符）`, tag)
	}
	for i, r := range tag {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '.', r == '-':
		default:
			return fmt.Errorf(`滚动标签 %s 含有非法字符 %q（仅允许字母、数字、下划线、点与中划线）`, tag, r)
		}
		if i == 0 && (r == '.' || r == '-') {
			return fmt.Errorf(`滚动标签 %s 不能以 . 或 - 开头`, tag)
		}
	}
	return nil
}

// withStoreDevChannel 按开发版开关补齐 dev 渠道：
//   - 声明了 dev = true 但渠道列表里没有开发版：自动补一个（镜像沿用缺省渠道的
//     模板，通常引用 ${STORE_IMAGE_TAG}，滚动标签取 dev_tag）；
//   - 渠道列表已有开发版：未写 tag 时补上 dev_tag。
func withStoreDevChannel(list []StoreChannel, opt storeChannelOptions) []StoreChannel {
	for i := range list {
		if strings.Compare(list[i].Name, StoreChannelDev) != 0 {
			continue
		}
		if strings.Compare(list[i].Tag, ``) == 0 && strings.Compare(opt.tag, ``) != 0 {
			list[i].Tag = opt.tag
		}
		return list
	}
	if !opt.enabled {
		return list
	}
	base := list[0]
	for _, ch := range list {
		if ch.Default {
			base = ch
			break
		}
	}
	label := StoreChannelLabel(StoreChannelDev)
	list = append(list, StoreChannel{
		Name:        StoreChannelDev,
		Label:       label,
		Image:       base.Image,
		Tag:         opt.tag,
		Description: `开发版：镜像标签固定跟随滚动标签 ` + opt.tag,
	})
	return list
}

// storeChannelImageTag 本次安装的镜像标签：渠道声明滚动标签时固定跟随它
// （开发版安装不再受「安装版本」下拉影响），否则跟随安装版本。
func storeChannelImageTag(channel StoreChannel, vars map[string]string) string {
	if tag := strings.TrimSpace(channel.Tag); strings.Compare(tag, ``) != 0 {
		return tag
	}
	return vars[builtinStoreVarPrefix+`APP_VERSION`]
}

// storeChannelRollingTag 选中渠道声明的滚动标签（未声明返回空串）
func storeChannelRollingTag(spec *StoreAppSpec, name string) string {
	if spec == nil {
		return ``
	}
	return strings.TrimSpace(ResolveStoreChannel(spec, name).Tag)
}

// storeChannelHasRollingTag 选中的渠道是否声明了滚动标签（开发版）。
// 声明后镜像 tag 由滚动标签决定，安装版本 tag 不再参与镜像渲染。
func storeChannelHasRollingTag(spec *StoreAppSpec, name string) bool {
	return strings.Compare(storeChannelRollingTag(spec, name), ``) != 0
}
