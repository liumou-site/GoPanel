// store_upgrade_preview.go 一键更新预览：更新前把「升到什么版本」摊开给用户。
//
// 口径按部署类型分流：二进制应用按版本 tag（与更新任务同源，storeUpgradeInfoFor →
// storeUpgradeTargetTags 快照），并补发布说明；Docker 应用以镜像摘要为主、镜像 tag
// 为辅（store_docker_update.go），没有目标 tag / 发布页时只说明哪个镜像有更新及两侧摘要。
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
		Type:                 storeVersionSourceType(app, spec, installed),
		CurrentVersion:       installed.Version,
		CurrentVersionSource: `record`,
	}
	if probe, ok := storeProbeInstalledVersion(installed, spec); ok {
		out.CurrentVersion = probe
		out.CurrentVersionSource = `probe`
	}
	info := s.storeUpgradeInfoFor(storeUpgradeInfoParams{App: app, Spec: spec, Installed: installed, CurrentVersion: out.CurrentVersion, Wait: storeDockerUpdatePreviewWait})
	out.UpdateMode = info.Mode
	out.HasUpdate = info.Upgradable
	out.ImageRef = info.ImageRef
	out.CurrentImageDigest = info.CurrentImageDigest
	out.TargetImageDigest = info.TargetImageDigest
	out.TargetTag = info.TargetTag
	out.LatestVersion = info.LatestVersion
	out.IsLatest = info.IsLatest
	out.Warning = info.Warning
	// 只有二进制应用按 tag 比较，才补平台发布信息；Docker 镜像更新没有发布页与说明
	if strings.Compare(info.Mode, `tag`) == 0 && strings.Compare(info.TargetTag, ``) != 0 {
		fillStoreUpgradeTarget(out, app, spec, info.TargetTag)
	}
	return out, nil
}

// storeProbeInstalledVersion 探测已安装二进制应用的实际运行版本：
// 只对「安装类型为 binary + 描述声明了 version_arg」的记录执行，其余返回 false。
func storeProbeInstalledVersion(installed *storedata.Installed, spec *StoreAppSpec) (string, bool) {
	if installed == nil || spec == nil {
		return ``, false
	}
	typ := storeVersionSourceType(nil, spec, installed)
	if strings.Compare(typ, StoreTypePackage) == 0 && spec.Package != nil {
		meta := storePackageReadMeta(installed.WorkDir)
		if strings.Compare(meta.Name, ``) == 0 {
			meta.Name = spec.Package.Name
		}
		if strings.Compare(meta.Format, ``) == 0 {
			meta.Format, _ = storePackageSelectFormat(spec.Package.Types)
		}
		version := storePackageCurrentVersion(meta.Format, meta.Name)
		return version, strings.Compare(version, ``) != 0
	}
	if spec.Binary == nil || strings.Compare(strings.TrimSpace(spec.Binary.VersionArg), ``) == 0 || strings.Compare(typ, StoreTypeBinary) != 0 {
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
