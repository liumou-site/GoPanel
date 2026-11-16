// store_installed_upgrade.go 已安装列表的「当前实际版本 + 目标版本」填充。
//
// 与 store_upgrade_preview.go 同一口径：当前版本优先取二进制应用的探测值
// （应用内自更新后安装记录已过时），目标 tag 与更新任务同源；可升级记录再补
// 平台发布信息（发布时间 / 预发布标记 / 通道），让卡片直接显示
// 「可升级 v0.4.2 · 预发布」。
//
// 性能：探测受 60 秒缓存与「仅声明 version_arg 的二进制应用」双重限制；
// 发布信息只对可升级记录取，并发上限 4 且走 10 分钟缓存，失败静默不影响列表。
package service

import (
	"strings"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"go.uber.org/zap"
)

// storeInstalledVersionLimit 列表补发布信息的并发上限（纯网络 IO）
const storeInstalledVersionLimit = 4

// storeInstalledUpgradeMetaTask 待补发布信息的一条记录
type storeInstalledUpgradeMetaTask struct {
	view *storedata.InstalledView
	app  *storedata.App
	spec *StoreAppSpec
	tag  string
}

// fillInstalledVersionInfo 为一条已安装视图补「当前实际版本 / 可升级 / 目标 tag」。
// 需要平台发布信息时返回待办任务，由调用方并发处理（避免循环里串行请求）。
func fillInstalledVersionInfo(view *storedata.InstalledView, app *storedata.App) *storeInstalledUpgradeMetaTask {
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		spec = nil
	}
	current := strings.TrimSpace(view.Version)
	view.CurrentVersion = current
	view.CurrentVersionSource = `record`
	if storeInstalledViewType(view, app) == StoreTypeBinary && spec != nil && spec.Binary != nil {
		if probe, ok := storeBinaryProbeVersion(view.WorkDir, spec.Binary.BinaryPath, spec.Binary.VersionArg); ok {
			current = probe
			view.CurrentVersion = probe
			view.CurrentVersionSource = `probe`
		}
	}
	tag, upgradable := storeAppUpgradeTarget(app, spec, current)
	view.Upgradable = upgradable
	if !upgradable {
		return nil
	}
	view.TargetTag = tag
	view.TargetChannel, view.TargetChannelLabel = storeTargetReleaseChannel(spec, tag, false)
	return &storeInstalledUpgradeMetaTask{view: view, app: app, spec: spec, tag: tag}
}

// storeInstalledViewType 视图的部署类型：安装记录固化值优先，旧记录为空时取应用描述
func storeInstalledViewType(view *storedata.InstalledView, app *storedata.App) string {
	if view != nil {
		if typ := strings.TrimSpace(view.Type); typ != `` {
			return typ
		}
	}
	if app != nil {
		return strings.TrimSpace(app.Type)
	}
	return ``
}

// fillInstalledTargetMeta 并发补目标版本的发布信息（发布时间 / 预发布 / 通道）。
// 失败只记日志：平台不可用不影响列表与更新操作，前端按「未知」展示。
func fillInstalledTargetMeta(tasks []*storeInstalledUpgradeMetaTask) {
	if len(tasks) == 0 {
		return
	}
	sem := make(chan struct{}, storeInstalledVersionLimit)
	var wg sync.WaitGroup
	for _, task := range tasks {
		if task == nil {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(t *storeInstalledUpgradeMetaTask) {
			defer wg.Done()
			defer func() { <-sem }()
			meta, err := storeAppReleaseMeta(t.app, t.tag)
			if err != nil {
				logger.Warn(`获取应用目标版本发布信息失败`,
					zap.String(`ident`, t.view.Ident), zap.String(`tag`, t.tag), zap.Error(err))
				return
			}
			t.view.TargetPrerelease = meta.Prerelease
			if !meta.PublishedAt.IsZero() {
				t.view.TargetPublishedAt = meta.PublishedAt.Unix()
			}
			t.view.TargetChannel, t.view.TargetChannelLabel = storeTargetReleaseChannel(t.spec, t.tag, meta.Prerelease)
		}(task)
	}
	wg.Wait()
}
