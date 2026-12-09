// store_channel.go 版本类型（渠道）与支持架构。
//
//   - 渠道取值固定三档：stable（稳定版）/ beta（测试版）/ dev（开发版），
//     应用可声明多个渠道并各自指定镜像，安装时由用户选择；
//   - 未声明渠道的应用视为单渠道「稳定版」；开发版由 dev / dev_tag 成对声明；
//   - 应用可声明支持的 CPU 架构，未声明表示不限；安装前按当前主机架构拦截。
package service

import (
	"fmt"
	"runtime"
	"strings"
)

// 版本类型（渠道）取值
const (
	StoreChannelStable = `stable`
	StoreChannelBeta   = `beta`
	StoreChannelDev    = `dev`
)

// 渠道内置变量（安装时注入 compose 模板）
const (
	storeVarChannel      = `CHANNEL`
	storeVarChannelLabel = `CHANNEL_LABEL`
	storeVarChannelImage = `CHANNEL_IMAGE`
	// storeVarImageTag 本次安装的镜像标签：渠道声明滚动标签（如开发版 dev）时取该标签，
	// 否则跟随安装版本 tag。渠道镜像写成 `${IMAGE}:${STORE_IMAGE_TAG}` 即可让
	// 「开发版跟随滚动标签、稳定版跟随版本 tag」的规则生效，无需再声明独立的标签参数。
	storeVarImageTag = `STORE_IMAGE_TAG`
)

// storeChannelLabels 渠道内置中文名
var storeChannelLabels = map[string]string{
	StoreChannelStable: `稳定版`,
	StoreChannelBeta:   `测试版`,
	StoreChannelDev:    `开发版`,
}

// StoreChannelLabel 返回渠道展示名（未内置的取值回退为渠道名本身）
func StoreChannelLabel(name string) string {
	if label, ok := storeChannelLabels[name]; ok {
		return label
	}
	return name
}

// normalizeStoreChannels 规范化渠道列表：丢弃非法渠道名（固定三档）与重复项，
// 按开发版开关补充 dev 渠道，保证恰好一个缺省渠道；未声明或全部非法时
// 回退为单个稳定版渠道。
func normalizeStoreChannels(raw []channelRaw, opt storeChannelOptions) []StoreChannel {
	out := make([]StoreChannel, 0, len(raw)+1)
	seen := map[string]bool{}
	for _, item := range raw {
		name := strings.ToLower(strings.TrimSpace(item.Name))
		if _, ok := storeChannelLabels[name]; !ok || seen[name] {
			continue
		}
		seen[name] = true
		label := StoreChannelLabel(name)
		if custom := strings.TrimSpace(item.Label); strings.Compare(custom, ``) != 0 {
			label = custom
		}
		out = append(out, StoreChannel{
			Name:        name,
			Label:       label,
			Image:       strings.TrimSpace(item.Image),
			Tag:         strings.TrimSpace(item.Tag),
			Description: strings.TrimSpace(item.Description),
			Default:     item.Default,
		})
	}
	if len(out) == 0 {
		out = append(out, StoreChannel{
			Name:    StoreChannelStable,
			Label:   StoreChannelLabel(StoreChannelStable),
			Default: true,
		})
	}
	return withSingleDefaultChannel(withStoreDevChannel(out, opt))
}

// withSingleDefaultChannel 保证只有一个缺省渠道（多个标记时取首个，均未标记时取首个）
func withSingleDefaultChannel(list []StoreChannel) []StoreChannel {
	found := false
	for i := range list {
		if list[i].Default && !found {
			found = true
			continue
		}
		list[i].Default = false
	}
	if !found {
		list[0].Default = true
	}
	return list
}

// DefaultStoreChannel 返回应用的缺省渠道（未声明渠道时返回稳定版）
func DefaultStoreChannel(spec *StoreAppSpec) StoreChannel {
	for _, ch := range spec.Channels {
		if ch.Default {
			return ch
		}
	}
	if len(spec.Channels) > 0 {
		return spec.Channels[0]
	}
	return StoreChannel{Name: StoreChannelStable, Label: StoreChannelLabel(StoreChannelStable), Default: true}
}

// ResolveStoreChannel 按名称取渠道；名称为空或未命中时回退缺省渠道
func ResolveStoreChannel(spec *StoreAppSpec, name string) StoreChannel {
	normalized := strings.ToLower(strings.TrimSpace(name))
	for _, ch := range spec.Channels {
		if strings.Compare(ch.Name, normalized) == 0 {
			return ch
		}
	}
	return DefaultStoreChannel(spec)
}

// CheckStoreChannel 校验安装时选择的渠道（空值表示使用缺省渠道）
func CheckStoreChannel(spec *StoreAppSpec, name string) error {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if strings.Compare(normalized, ``) == 0 {
		return nil
	}
	for _, ch := range spec.Channels {
		if strings.Compare(ch.Name, normalized) == 0 {
			return nil
		}
	}
	return fmt.Errorf(`版本类型 %s 不在该应用支持的渠道内`, name)
}

// ApplyStoreChannelVars 注入渠道内置变量并返回选中的渠道。
// CHANNEL_IMAGE 会先用当前变量渲染，故渠道镜像可写成 ${DBX_IMAGE}、${TAG} 这类引用。
//
// STORE_IMAGE_TAG 表示本次安装的镜像标签：渠道声明了滚动标签（如开发版 dev）时
// 固定取该标签，否则跟随安装版本 tag（STORE_APP_VERSION）——渠道镜像统一写成
// `${IMAGE}:${STORE_IMAGE_TAG}` 即自动满足「开发版跟随滚动标签、稳定版跟随版本 tag」。
//
// 渲染**反复进行直到结果不再变化**（上限 storeChannelRenderRounds 轮）：
// 被引用的变量值本身可能还含 ${} 占位（如 DBX_IMAGE 选的是加速源、
// 又由另一个变量拼出 `reg/owner/name:${TAG}`），只展开一层会把
// `${TAG}` 当字面量写进 .env —— compose 对 .env 的值不做二次插值，
// 容器最终会拿带占位符的镜像名去拉取。多轮展开保证 CHANNEL_IMAGE
// 落盘时是一条可直接使用的镜像地址。
func ApplyStoreChannelVars(spec *StoreAppSpec, name string, vars map[string]string) StoreChannel {
	channel := ResolveStoreChannel(spec, name)
	vars[storeVarChannel] = channel.Name
	vars[storeVarChannelLabel] = channel.Label
	vars[storeVarImageTag] = storeChannelImageTag(channel, vars)
	vars[storeVarChannelImage] = renderStoreChannelImage(channel.Image, vars)
	return channel
}

// storeChannelRenderRounds 渠道镜像的最大展开轮数（纯防御：变量间循环引用时停下）。
const storeChannelRenderRounds = 8

// renderStoreChannelImage 反复渲染渠道镜像模板直到结果稳定。
func renderStoreChannelImage(template string, vars map[string]string) string {
	rendered := template
	for i := 0; i < storeChannelRenderRounds; i++ {
		next := RenderStoreTemplate(rendered, vars)
		if strings.Compare(next, rendered) == 0 {
			break
		}
		rendered = next
	}
	return rendered
}

// storeArchAliases CPU 架构别名归一化（取值与 Go 运行时 GOARCH 对齐）
var storeArchAliases = map[string]string{
	`amd64`: `amd64`, `x86_64`: `amd64`, `x64`: `amd64`,
	`arm64`: `arm64`, `aarch64`: `arm64`, `arm64v8`: `arm64`,
	`arm`: `arm`, `armv7`: `arm`, `armv7l`: `arm`,
	`386`: `386`, `i386`: `386`, `i686`: `386`, `x86`: `386`,
}

// normalizeStoreArch 规范化支持的架构列表：已知别名归一为 GOARCH 取值，
// 未知取值原样保留（丢弃会把「限定架构」误变成「不限架构」），并去重。
func normalizeStoreArch(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		value := strings.ToLower(strings.TrimSpace(item))
		if strings.Compare(value, ``) == 0 {
			continue
		}
		arch := value
		if normalized, ok := storeArchAliases[value]; ok {
			arch = normalized
		}
		if seen[arch] {
			continue
		}
		seen[arch] = true
		out = append(out, arch)
	}
	return out
}

// HostArch 当前主机 CPU 架构（与面板二进制一致）
func HostArch() string { return runtime.GOARCH }

// CheckStoreArch 校验当前主机架构是否受应用支持（未声明架构表示不限）
func CheckStoreArch(spec *StoreAppSpec) error {
	if len(spec.Arch) == 0 {
		return nil
	}
	host := HostArch()
	for _, arch := range spec.Arch {
		if strings.Compare(arch, host) == 0 {
			return nil
		}
	}
	return fmt.Errorf(`应用 %s 不支持当前主机架构 %s（支持：%s）`,
		spec.Name, host, strings.Join(spec.Arch, `、`))
}

// wrapStoreList 把列表编码为「,a,b,」形式：便于用 LIKE '%,a,%' 精确匹配单项，
// 避免 arm 误命中 arm64 这类前缀包含
func wrapStoreList(items []string) string {
	if len(items) == 0 {
		return ``
	}
	return `,` + strings.Join(items, `,`) + `,`
}

// unwrapStoreList 解析「,a,b,」形式的列表（兼容不带前后逗号的旧写法）
func unwrapStoreList(value string) []string { //nolint:unused // 仅供单元测试使用
	trimmed := strings.Trim(strings.TrimSpace(value), `,`)
	if strings.Compare(trimmed, ``) == 0 {
		return nil
	}
	parts := strings.Split(trimmed, `,`)
	out := make([]string, 0, len(parts))
	for _, item := range parts {
		if item = strings.TrimSpace(item); strings.Compare(item, ``) != 0 {
			out = append(out, item)
		}
	}
	return out
}

// storeChannelNames 取渠道名列表（供模型列落库）
func storeChannelNames(channels []StoreChannel) []string {
	out := make([]string, 0, len(channels))
	for _, ch := range channels {
		out = append(out, ch.Name)
	}
	return out
}
