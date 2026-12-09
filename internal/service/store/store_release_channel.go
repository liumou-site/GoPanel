// store_release_channel.go 目标版本的「发布通道」判定。
//
// 与应用渠道（stable / beta / dev，安装时由用户选择）不同，这里的口径来自
// **平台发布类型**：发布平台的 Release 记录可以标记预发布（prerelease），
// 加上应用声明的滚动标签（dev_tag），即可区分「这次要装的是正式版、预发布还是
// 开发版」。展示名与渠道结构解耦，避免两套语义混用。
package service

import "strings"

// 发布通道取值（UpgradePreview.TargetChannel / InstalledView.TargetChannel）
const (
	StoreReleaseChannelStable     = `stable`     // 正式版（平台未标记预发布）
	StoreReleaseChannelPrerelease = `prerelease` // 预发布（平台 Release 标记 prerelease）
	StoreReleaseChannelDev        = `dev`        // 开发版（滚动标签，如 dev_tag = "dev"）
)

// storeReleaseChannelLabels 发布通道展示名
var storeReleaseChannelLabels = map[string]string{
	StoreReleaseChannelStable:     `正式版`,
	StoreReleaseChannelPrerelease: `预发布`,
	StoreReleaseChannelDev:        `开发版`,
}

// StoreReleaseChannelLabel 返回发布通道展示名（未内置取值回退为通道名本身）
func StoreReleaseChannelLabel(name string) string {
	if label, ok := storeReleaseChannelLabels[name]; ok {
		return label
	}
	return name
}

// storeTargetReleaseChannel 判定目标 tag 的发布通道，返回 (通道, 展示名)。
//   - tag 命中应用声明的滚动标签（[channels].tag / dev_tag）→ 开发版；
//   - 平台 Release 标记 prerelease → 预发布；
//   - 其余（含平台没有 Release 记录）→ 正式版。
func storeTargetReleaseChannel(spec *StoreAppSpec, tag string, prerelease bool) (string, string) {
	name := StoreReleaseChannelStable
	switch {
	case storeTagIsRolling(spec, tag):
		name = StoreReleaseChannelDev
	case prerelease:
		name = StoreReleaseChannelPrerelease
	}
	return name, StoreReleaseChannelLabel(name)
}

// storeTagIsRolling 判断 tag 是否是应用声明的滚动标签（开发版）。
// 滚动标签没有「更高版本」概念，安装时固定跟随，不应参与版本比较。
func storeTagIsRolling(spec *StoreAppSpec, tag string) bool {
	tag = strings.TrimSpace(tag)
	if spec == nil || strings.Compare(tag, ``) == 0 {
		return false
	}
	if devTag := strings.TrimSpace(spec.DevTag); strings.Compare(devTag, ``) != 0 && strings.Compare(devTag, tag) == 0 {
		return true
	}
	for _, channel := range spec.Channels {
		if strings.Compare(strings.TrimSpace(channel.Tag), tag) == 0 {
			return true
		}
	}
	return false
}
