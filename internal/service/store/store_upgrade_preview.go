// store_upgrade_preview.go 一键更新预览：更新前把「升到什么版本」摊开给用户。
//
// 数据来源与更新任务同源（storeAppUpgradeTarget → storeVersionTagFetcher），
// 保证弹窗里看到的目标 tag 就是后台任务真正会装的版本；发布说明、发布时间与
// 预发布标记来自发布平台（store_release_info.go），取不到只降级提示、不阻断。
//
// 当前版本以「实际运行版本」为准：二进制应用声明 [binary] version_arg 后，
// 应用内自更新导致的记录过时会被探测值纠正（见 store_binary_version.go）。
package service

import (
	"fmt"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
)

// UpgradePreview 组装一次一键更新预览（只读，不改变任何状态）。
func (s *StoreService) UpgradePreview(id uint) (*storedata.UpgradePreview, error) {
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	app, err := s.storeUpgradeApp(installed)
	if err != nil {
		return nil, err
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return nil, fmt.Errorf(`应用描述解析失败: %w`, err)
	}
	out := &storedata.UpgradePreview{
		Id:                   installed.Id,
		Ident:                installed.Ident,
		Type:                 storeInstalledType(installed),
		CurrentVersion:       installed.Version,
		CurrentVersionSource: `record`,
	}
	if probe, ok := storeProbeInstalledVersion(installed, spec); ok {
		out.CurrentVersion = probe
		out.CurrentVersionSource = `probe`
	}
	tag, upgradable := storeAppUpgradeTarget(app, spec, out.CurrentVersion)
	out.HasUpdate = upgradable
	out.TargetTag = tag
	if tag != `` {
		fillStoreUpgradeTarget(out, app, spec, tag)
	}
	return out, nil
}

// storeProbeInstalledVersion 探测已安装二进制应用的实际运行版本：
// 只对「安装类型为 binary + 描述声明了 version_arg」的记录执行，其余返回 false。
func storeProbeInstalledVersion(installed *storedata.Installed, spec *StoreAppSpec) (string, bool) {
	if installed == nil || spec == nil || spec.Binary == nil {
		return ``, false
	}
	if strings.TrimSpace(spec.Binary.VersionArg) == `` || storeInstalledType(installed) != StoreTypeBinary {
		return ``, false
	}
	return storeBinaryProbeVersion(installed.WorkDir, spec.Binary.BinaryPath, spec.Binary.VersionArg)
}

// fillStoreUpgradeTarget 填充目标版本的发布通道与平台发布信息：
// 平台不可用时保留通道判定与 tag，只写 warning 说明降级原因。
func fillStoreUpgradeTarget(out *storedata.UpgradePreview, app *storedata.App, spec *StoreAppSpec, tag string) {
	out.TargetChannel, out.TargetChannelLabel = storeTargetReleaseChannel(spec, tag, false)
	meta, err := storeAppReleaseMeta(app, tag)
	if err != nil {
		out.Warning = fmt.Sprintf(`获取该版本的发布信息失败：%v`, err)
		return
	}
	out.TargetPrerelease = meta.Prerelease
	if !meta.PublishedAt.IsZero() {
		out.TargetPublishedAt = meta.PublishedAt.Unix()
	}
	out.ReleaseNotes = meta.Notes
	out.ReleaseURL = meta.URL
	out.TargetChannel, out.TargetChannelLabel = storeTargetReleaseChannel(spec, tag, meta.Prerelease)
	if !meta.Found {
		out.Warning = `该版本未提供发布说明`
	}
}
