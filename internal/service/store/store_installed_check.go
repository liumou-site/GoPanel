// store_installed_check.go 已安装应用的「主动全部更新检测」。
//
// 列表接口为了不阻塞请求，二进制版本探测走 60 秒缓存、Docker 镜像摘要只读
// 缓存并触发后台刷新；用户主动点「检查更新」时需要绕开这些缓存，等检测真正
// 完成后前端再刷新一次列表，卡片与更新预览的版本才会一致。
package service

import (
	"context"
	"sync"
	"sync/atomic"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
)

// CheckInstalledUpdates 主动检测全部已安装应用的最新版本。
// 返回成功发起检测的应用数；单应用失败只跳过，不影响其余应用。
func (s *StoreService) CheckInstalledUpdates(ctx context.Context) (int, error) {
	rows, err := storeinstalledrepo.New().ListAll()
	if err != nil {
		return 0, err
	}
	var checked atomic.Int32
	sem := make(chan struct{}, storeInstalledVersionLimit)
	var wg sync.WaitGroup
scheduling:
	for _, row := range rows {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			break scheduling
		}
		wg.Add(1)
		go func(inst *storedata.Installed) {
			defer wg.Done()
			defer func() { <-sem }()
			if s.checkInstalledUpdate(inst) {
				checked.Add(1)
			}
		}(row)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return int(checked.Load()), err
	}
	return int(checked.Load()), nil
}

// checkInstalledUpdate 失效单个应用的检测缓存并重新检测。
// binary 重新探测实际运行版本并回填缓存；docker 等待镜像摘要检测完成。
// 应用已从商店下架时跳过（没有描述就无法定位可执行文件 / 镜像）。
func (s *StoreService) checkInstalledUpdate(inst *storedata.Installed) bool {
	app, err := s.storeUpgradeApp(inst)
	if err != nil {
		return false
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return false
	}
	switch storeInstalledType(inst) {
	case StoreTypeBinary:
		if spec.Binary == nil {
			return false
		}
		clearStoreBinaryVersionCache(inst.WorkDir, spec.Binary.BinaryPath)
		storeBinaryProbeVersion(inst.WorkDir, spec.Binary.BinaryPath, spec.Binary.VersionArg)
		return true
	case StoreTypeDocker:
		clearStoreDockerUpdateCache(inst.Ident)
		s.storeDockerAppUpdateStatus(app, inst, storeDockerUpdateCheckTimeout)
		return true
	}
	return false
}
