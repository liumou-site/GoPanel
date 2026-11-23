// store_app_tag_daily.go 应用版本 tag 的每日同步（落库到 store_app_tag）。
//
// 目标（2026-11-24 用户要求）：安装向导不再每次进页面都请求远端，版本列表
// 与服务端每日同步的结果一致，并展示「最后一次更新」时间。
//
// 循环口径（与仓库源每日同步 store_repo_auto.go 同构）：
//   - 启动时补一轮到期应用（从未同步或距上次尝试超过一天），之后每小时检查；
//   - 单应用失败不影响其它应用，失败也压到 24 小时后（避免每次检查都重试）；
//   - 并发上限 4：镜像站/平台接口对并发敏感，串行又太慢；
//   - 应用描述变化（Spec 摘要不一致）视为到期，立即重新取数。
package service

import (
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeapptagrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapptag"

	"go.uber.org/zap"
)

const (
	// storeAppTagCheckInterval 到期检查粒度：每小时看一眼（与仓库源自动同步一致）。
	storeAppTagCheckInterval = time.Hour
	// storeAppTagSyncWorkers 单轮同步的并发上限。
	storeAppTagSyncWorkers = 4
)

// storeAppTagSyncOnce 保证进程内只有一条每日同步循环。
var storeAppTagSyncOnce sync.Once

// StartAppTagDailySync 启动应用版本 tag 每日同步（幂等；进程生命周期内单 goroutine）。
func (s *StoreService) StartAppTagDailySync() {
	storeAppTagSyncOnce.Do(func() {
		go s.appTagSyncLoop()
	})
}

// appTagSyncLoop 常驻循环：启动先补一轮到期应用，之后每小时检查一次。
func (s *StoreService) appTagSyncLoop() {
	s.syncDueAppTags()
	ticker := time.NewTicker(storeAppTagCheckInterval)
	defer ticker.Stop()
	for range ticker.C {
		s.syncDueAppTags()
	}
}

// syncDueAppTags 遍历全部应用，同步到期（无快照 / 快照过期 / 描述变化）的版本列表。
// 后台循环不能因为单个应用失败就退出：panic 兜住，失败只记录并由快照保留旧列表。
func (s *StoreService) syncDueAppTags() {
	defer func() {
		if r := recover(); r != nil {
			logger.Error(`应用版本 tag 每日同步异常`, zap.Any(`panic`, r))
		}
	}()
	apps, err := storeapprepo.New().List(nil)
	if err != nil {
		logger.Warn(`读取应用列表失败，跳过本轮版本 tag 同步`, zap.Error(err))
		return
	}
	due, stale := storeAppTagDueApps(apps, time.Now())
	if len(due) == 0 {
		s.cleanAppTagOrphans(apps)
		return
	}
	failed := 0
	sem := make(chan struct{}, storeAppTagSyncWorkers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, app := range due {
		wg.Add(1)
		sem <- struct{}{}
		go func(app *storedata.App) {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() {
				if r := recover(); r != nil {
					logger.Warn(`同步应用版本 tag 异常`,
						zap.String(`app`, app.RepoKey+`/`+app.Ident), zap.Any(`panic`, r))
					mu.Lock()
					failed++
					mu.Unlock()
				}
			}()
			if err := storeAppTagSyncOne(app, ``); err != nil {
				mu.Lock()
				failed++
				mu.Unlock()
			}
		}(app)
	}
	wg.Wait()
	s.cleanAppTagOrphans(apps)
	logger.Info(`应用版本 tag 每日同步完成`,
		zap.Int(`apps`, len(due)), zap.Int(`failed`, failed), zap.Int(`stale`, stale))
}

// storeAppTagDueApps 挑出需要同步的应用，并统计快照已过期（仍可用但要提示）的数量。
func storeAppTagDueApps(apps []*storedata.App, now time.Time) (due []*storedata.App, stale int) {
	snapshots := map[string]*storedata.AppTag{}
	if rows, err := storeapptagrepo.New().ListAll(); err == nil {
		for _, row := range rows {
			snapshots[row.RepoKey+`#`+row.Ident+`#`+row.Type] = row
		}
	}
	for _, app := range apps {
		typ := storeAppTagInstallType(app)
		snapshot := snapshots[app.RepoKey+`#`+app.Ident+`#`+typ]
		if storeAppTagSnapshotFresh(snapshot, app, now) {
			continue
		}
		if snapshot != nil {
			stale++
		}
		due = append(due, app)
	}
	return due, stale
}

// storeAppTagInstallType 应用实际取数的安装类型（与缓存键、快照键同一归一化口径）。
func storeAppTagInstallType(app *storedata.App) string {
	spec, _ := ParseStoreApp([]byte(app.Spec))
	return storeAppVersionType(app, spec, ``)
}

// storeAppTagSyncOne 单个应用的一次同步：实时取数 → 落库（失败保留旧列表）。
// 每日任务与「刷新版本」共用这一入口，保证两条路径的落库口径一致。
func storeAppTagSyncOne(app *storedata.App, typ string) error {
	if app == nil {
		return nil
	}
	spec, specErr := ParseStoreApp([]byte(app.Spec))
	installType := storeAppVersionType(app, spec, typ)
	if specErr != nil || spec == nil {
		// 描述解析不了：仍然落一条失败快照，避免每小时重复解析
		storeAppTagSnapshotSave(app, installType, nil, specErr)
		return specErr
	}
	result, err := storeAppVersionTags(app, spec, installType)
	storeAppTagSnapshotSave(app, installType, result, err)
	return err
}

// cleanAppTagOrphans 清理已不存在的应用留下的快照（仓库同步删过应用后表不会膨胀）。
func (s *StoreService) cleanAppTagOrphans(apps []*storedata.App) {
	rows, err := storeapptagrepo.New().ListAll()
	if err != nil {
		return
	}
	alive := make(map[string]bool, len(apps))
	for _, app := range apps {
		alive[app.RepoKey+`#`+app.Ident] = true
	}
	for _, row := range rows {
		if alive[row.RepoKey+`#`+row.Ident] {
			continue
		}
		if err := storeapptagrepo.New().DeleteByKey(row.RepoKey, row.Ident); err != nil {
			logger.Debug(`清理应用版本 tag 快照失败`,
				zap.String(`app`, row.RepoKey+`/`+row.Ident), zap.Error(err))
		}
	}
}
