// store_repo_auto.go 应用仓库源的每日自动更新。
//
// 仓库源（应用源）的内容会随上游发版变化，但面板只在「新增源 / 手动点同步」
// 时拉取，长期运行会一直展示旧版本。这里补一条进程内常驻循环：
//   - 启动时只同步「从未同步或已超过一天」的源，避免频繁重启变成连发请求；
//   - 之后每小时检查一次，只同步到期（距上次成功同步满 24 小时）的源；
//   - 单个源失败不影响其它源，且该源 24 小时内不再自动重试；
//   - 单源同步由 SyncRepo 负责「最多重试 3 次、单次 120 秒超时」。
package service

import (
	"math"
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storereporepo "cnb.cool/liumou178/GoPanel/internal/repository/storerepo"

	"go.uber.org/zap"
)

const (
	// StoreAutoSyncInterval 应用源自动更新周期：每天一次。
	StoreAutoSyncInterval = 24 * time.Hour
	// storeAutoSyncCheckInterval 到期检查粒度：每小时看一眼，避免重启把 24 小时窗口拖长。
	storeAutoSyncCheckInterval = time.Hour
	// storeSyncMaxRetries 单源首次失败后最多再重试 3 次（含首次共 4 次尝试）。
	storeSyncMaxRetries = 3
)

// storeSourceTimeout 单源单次同步的最大耗时（含索引与全部应用描述拉取）。
// 变量而非常量，便于单测缩短超时验证重试逻辑。
var storeSourceTimeout = 120 * time.Second

// storeAutoSyncOnce 保证进程内只有一条每日同步循环。
var storeAutoSyncOnce sync.Once

// storeAutoNextAttempt 单源下一次允许自动尝试的时间（内存节流）：
// 失败源也会被压到 24 小时后，避免每小时检查时反复重试打爆上游。
var storeAutoNextAttempt sync.Map

// StartDailySync 启动应用源每日自动更新（幂等；进程生命周期内单 goroutine）。
func (s *StoreService) StartDailySync() {
	storeAutoSyncOnce.Do(func() {
		go s.autoSyncLoop()
	})
}

// autoSyncLoop 常驻循环：启动先补一次到期源，之后每小时检查是否有源到期。
func (s *StoreService) autoSyncLoop() {
	s.syncDueRepos()
	ticker := time.NewTicker(storeAutoSyncCheckInterval)
	defer ticker.Stop()
	for range ticker.C {
		s.syncDueRepos()
	}
}

// syncDueRepos 遍历全部启用的仓库源，逐个同步已经到期的（从未同步或超过一天）。
// 每源单独处理：一个源失败不影响其它源，失败也让该源 24 小时内不再自动重试。
// 后台循环不能因为一个源失败就退出：panic 兜住，失败只记录，等下一轮再试。
func (s *StoreService) syncDueRepos() {
	defer func() {
		if r := recover(); r != nil {
			logger.Error(`应用源每日更新异常`, zap.Any(`panic`, r))
		}
	}()

	repos, err := storereporepo.New().ListEnabled()
	if err != nil {
		logger.Warn(`读取应用源列表失败，跳过本轮自动更新`, zap.Error(err))
		return
	}
	now := time.Now()
	due := make([]*storedata.Repo, 0, len(repos))
	for _, repo := range repos {
		if !storeRepoDue(repo, now, StoreAutoSyncInterval) {
			continue
		}
		if next, ok := storeAutoNextAttempt.Load(repo.Id); ok {
			if nextAt, ok := next.(time.Time); ok && now.Before(nextAt) {
				continue
			}
		}
		due = append(due, repo)
	}
	if len(due) == 0 {
		return
	}

	total := 0
	for _, repo := range due {
		count, syncErr := s.SyncRepo(repo)
		storeAutoNextAttempt.Store(repo.Id, time.Now().Add(StoreAutoSyncInterval))
		if syncErr != nil {
			logger.Warn(`应用源自动更新失败`,
				zap.String(`name`, repo.Name), zap.String(`url`, repo.URL), zap.Error(syncErr))
			continue
		}
		total += count
	}
	logger.Info(`应用源自动更新完成`,
		zap.Int(`repos`, len(due)), zap.Int(`apps`, total))
}

// storeRepoDue 仓库源是否需要自动更新：从未同步，或最近一次成功同步已超过周期。
func storeRepoDue(repo *storedata.Repo, now time.Time, interval time.Duration) bool {
	if repo == nil {
		return false
	}
	if repo.LastSyncAt == 0 {
		return true
	}
	if interval <= 0 {
		interval = StoreAutoSyncInterval
	}
	if repo.LastSyncAt > math.MaxInt64 {
		// 超出 time.Unix 可表示范围的值只可能来自脏数据，按“需要重新同步”处理。
		return true
	}
	// #nosec G115 -- 上一行已做 MaxInt64 上界检查，uint 秒数转 int64 不会溢出。
	return now.Sub(time.Unix(int64(repo.LastSyncAt), 0)) >= interval
}
