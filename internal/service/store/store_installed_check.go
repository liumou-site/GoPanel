// store_installed_check.go 已安装应用的「主动更新检测」。
//
// 检测范围只有安装记录表里真正装过的应用，不扫描商店仓库、不触发仓库同步；
// 列表接口为了不阻塞请求，二进制版本探测走 60 秒缓存、Docker 镜像摘要只读
// 缓存并触发后台刷新；用户主动点「检查更新」时需要绕开这些缓存重新取数。
//
// 应用可能很多（每个 Docker 应用一次镜像摘要请求、每个二进制应用一次平台
// tag 请求），放在 HTTP 请求里必然超时，因此交给任务中心：接口只创建任务并
// 返回 task_id，前端轮询步骤 / 进度 / 日志，关掉页面也不影响执行。
package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// CheckInstalledUpdatesTask 创建「检测已安装应用更新」后台任务并立即返回任务 ID。
// 只遍历安装记录（已安装应用），不检测商店里未安装的应用。
// 同一资源已有运行中的检测任务时返回 tasksvc.ErrTaskRunning（防重入）。
func (s *StoreService) CheckInstalledUpdatesTask() (string, error) {
	rows, err := storeinstalledrepo.New().ListAll()
	if err != nil {
		return ``, err
	}
	if len(rows) == 0 {
		return ``, berrors.ErrInvalidInput
	}
	var checked, failed int
	steps := []tasksvc.Step{
		{
			Name: fmt.Sprintf(`检测 %d 个已安装应用`, len(rows)),
			Fn: func(ctx context.Context, runner *tasksvc.Runner) error {
				checked, failed = s.checkInstalledUpdatesWithProgress(ctx, rows, runner.Logf, runner.SetStepProgress)
				return nil // 单应用失败只跳过，不影响其余应用
			},
		},
		{
			Name: `汇总检测结果`,
			Fn: func(_ context.Context, runner *tasksvc.Runner) error {
				runner.SetResult(`检测完成：%d 个应用已检查，%d 个跳过或检测失败`, checked, failed)
				return nil
			},
		},
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeApp,
		Operate:      taskdata.OperateUpdateCheck,
		Name:         `检测已安装应用更新`,
		ResourceUuid: `installed-update-check`,
		ForceStop:    true, // 检测只是刷新缓存，中断后可重新检测，属无害任务
	}, steps...)
}

// checkInstalledUpdatesWithProgress 并发检测一批安装记录（上限 storeInstalledVersionLimit），
// 返回检测成功与跳过 / 失败的应用数；logf 可为 nil（单测直接调用时）。
// 按「已完成应用数」上报步骤内进度；并发检测时由原子计数保证完成量单调递增，
// 供任务进度条实时刷新。
func (s *StoreService) checkInstalledUpdatesWithProgress(ctx context.Context, rows []*storedata.Installed,
	logf func(string, ...any), onProgress func(done, total int)) (int, int) {
	var checked, failed, completed atomic.Int32
	total := len(rows)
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
			defer func() {
				if onProgress != nil {
					onProgress(int(completed.Add(1)), total)
				}
			}()
			if s.checkInstalledUpdate(inst) {
				checked.Add(1)
				if logf != nil {
					logf(`✔ %s 检测完成`, inst.Ident)
				}
				return
			}
			failed.Add(1)
			if logf != nil {
				logf(`✖ %s 跳过（应用已下架或缺少可检测信息）`, inst.Ident)
			}
		}(row)
	}
	wg.Wait()
	return int(checked.Load()), int(failed.Load())
}

// checkInstalledUpdate 失效单个应用的检测缓存并重新检测。
// binary 重新探测实际运行版本，并刷新平台最新 tag 缓存（列表随后直接命中）；
// docker 等待镜像摘要检测完成。应用已从商店下架时跳过（没有描述就无法定位
// 可执行文件 / 镜像）。
func (s *StoreService) checkInstalledUpdate(inst *storedata.Installed) bool {
	app, err := s.storeUpgradeApp(inst)
	if err != nil {
		return false
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return false
	}
	typ := storeVersionSourceType(app, spec, inst)
	// 版本列表与应用市场同源（本地快照）：主动检测必须刷新快照，否则列表判定
	// 读到的还是旧数据，表现为「点了检查更新却仍不显示升级」。
	s.storeUpgradeTargetTags(app, spec, typ, true)
	switch typ {
	case StoreTypeBinary:
		if spec.Binary == nil {
			return false
		}
		clearStoreBinaryVersionCache(inst.WorkDir, spec.Binary.BinaryPath)
		storeBinaryProbeVersion(inst.WorkDir, spec.Binary.BinaryPath, spec.Binary.VersionArg)
		return true
	case StoreTypePackage:
		if spec.Package == nil {
			return false
		}
		meta := storePackageReadMeta(inst.WorkDir)
		if strings.Compare(meta.Name, ``) == 0 {
			meta.Name = spec.Package.Name
		}
		if strings.Compare(meta.Format, ``) == 0 {
			meta.Format, _ = storePackageSelectFormat(spec.Package.Types)
		}
		storePackageCurrentVersion(meta.Format, meta.Name)
		return true
	case StoreTypeDocker:
		clearStoreDockerUpdateCache(inst.Ident)
		s.storeDockerAppUpdateStatus(app, inst, storeDockerUpdateCheckTimeout)
		return true
	}
	return false
}
